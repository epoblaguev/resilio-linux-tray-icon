// resilio-tray is a Linux system-tray application that monitors the local
// Resilio Sync daemon: live upload/download speeds, files-left progress,
// and global pause/resume, built with Go + Fyne.
//
// Connection settings (daemon URL, WebUI username and password) live in the
// system keyring (Secret Service / KWallet) — never in a plain-text file.
// When saved credentials exist, the app logs in silently at startup. The
// tray menu offers Open GUI, Pause/Resume Syncing, "Logout" (deletes the
// keyring item) and "Close" (quit); the live status is shown as the tray
// icon's hover tooltip, keeping the menu static so clicks always register.
// The tray icon carries a small status badge (paused / downloading /
// uploading / both / error) composited over the base icon at runtime.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"resilio-tray/internal/credentials"
	"resilio-tray/internal/resilio"
	"resilio-tray/internal/trayicon"
)

// iconPNG is the base tray icon, embedded as a pre-rendered PNG. The badge
// overlays in internal/trayicon are full-canvas overlays sized to match it
// (regenerate them with scripts/gen_badges.py if this icon's size changes).
//
//go:embed assets/icon.png
var iconPNG []byte

const pollInterval = 2 * time.Second

// trayApp holds the tray application state. The Resilio client and status
// line are guarded by mu because the poller runs on its own goroutine.
type trayApp struct {
	app  fyne.App
	desk desktop.App

	mu      sync.Mutex
	client  *resilio.Client
	status  string
	paused  bool
	pollGen int // incremented on each login; stale poll loops exit on mismatch

	iconState trayicon.State // badge currently shown; only touched on the UI thread
	menuSig   string         // last-rendered tray menu content; skip no-op rebuilds
	tooltip   string         // last-applied tray tooltip; only touched on the UI thread

	loginWin fyne.Window // login dialog, created on first use
}

func main() {
	a := app.NewWithID("io.github.epoblaguev.resilio-tray")
	icon := fyne.NewStaticResource("icon.png", iconPNG)
	a.SetIcon(icon)

	desk, ok := a.(desktop.App)
	if !ok {
		log.Println("resilio-tray: not running on a desktop platform; exiting")
		return
	}
	t := &trayApp{app: a, desk: desk, status: "Resilio Sync: not logged in"}

	t.desk.SetSystemTrayIcon(icon)
	t.refreshMenu()
	t.updateTooltip(t.status)

	// If credentials were saved in a previous run, log in silently.
	if saved, ok := credentials.Load(); ok {
		log.Println("resilio-tray: found saved credentials, attempting auto-login")
		go t.autoLogin(saved)
	} else {
		log.Println("resilio-tray: running; no saved credentials — use the tray menu to log in.")
	}

	a.Run()
}

// autoLogin tries the saved credentials in the background. On success the
// app goes straight to the live menu; on failure the login dialog opens
// pre-filled with the saved values plus the error.
func (t *trayApp) autoLogin(c credentials.Creds) {
	client := resilio.NewClient(c.URL, c.Username, c.Password)
	if err := client.Login(); err != nil {
		log.Println("resilio-tray: auto-login failed:", err)
		fyne.Do(func() {
			t.showLogin(&c, "Saved login failed: "+err.Error())
		})
		return
	}
	log.Println("resilio-tray: auto-login OK")
	fyne.Do(func() {
		t.mu.Lock()
		t.client = client
		t.status = "Resilio Sync: connecting..."
		t.mu.Unlock()
		t.refreshMenu()
		t.updateTooltip(t.status)
		t.startPollLoop()
	})
}

// refreshMenu rebuilds the tray menu, but only when the menu content
// actually changed since the last build. The menu is intentionally static
// (no live status line — that lives in the tray icon tooltip, see
// updateTooltip): Fyne tears the D-Bus menu down and re-adds it on every
// SetSystemTrayMenu call, which races with user clicks and swallows them
// when a rebuild lands while the menu is open. With a static menu,
// rebuilds only happen on real state changes (login/logout, pause
// toggling), so clicks reliably register. Called on the UI thread only,
// so menuSig needs no lock.
func (t *trayApp) refreshMenu() {
	t.mu.Lock()
	loggedIn := t.client != nil
	paused := t.paused
	t.mu.Unlock()

	sig := fmt.Sprintf("%t|%t", loggedIn, paused)
	if sig == t.menuSig {
		return
	}
	t.menuSig = sig

	var items []*fyne.MenuItem
	if !loggedIn {
		items = append(items, fyne.NewMenuItem("Login", func() {
			fyne.Do(func() { t.showLogin(nil, "") })
		}))
	} else {
		pauseLabel := "Pause Syncing"
		if paused {
			pauseLabel = "Resume Syncing"
		}
		items = append(items,
			fyne.NewMenuItem("Open GUI", func() { go t.openGUI() }),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(pauseLabel, func() { go t.togglePause() }),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Logout", func() {
				if err := credentials.Forget(); err != nil {
					log.Println("resilio-tray: could not forget credentials:", err)
					return
				}
				log.Println("resilio-tray: credentials forgotten; logging out")
				t.mu.Lock()
				t.client = nil
				t.status = "Resilio Sync: not logged in"
				t.paused = false
				t.mu.Unlock()
				t.refreshMenu()
				t.updateTrayIcon(trayicon.StateIdle)
				t.updateTooltip("Resilio Sync: not logged in")
			}),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Close", func() {
				log.Println("Close requested from tray menu — quitting")
				t.app.Quit()
			}),
		)
	}
	t.desk.SetSystemTrayMenu(fyne.NewMenu("Resilio Sync", items...))
}

// showLogin opens the login dialog: URL/username/password fields with Test,
// Save and Cancel buttons, plus a "Remember on this device" checkbox.
// prefill (optional) supplies previously saved values; note (optional) is
// shown as an initial status message, e.g. an auto-login failure.
func (t *trayApp) showLogin(prefill *credentials.Creds, note string) {
	if t.loginWin != nil {
		t.loginWin.Show()
		t.loginWin.RequestFocus()
		return
	}

	urlEntry := widget.NewEntry()
	urlEntry.SetText("http://localhost:8888")
	userEntry := widget.NewEntry()
	userEntry.SetPlaceHolder("WebUI username")
	passEntry := widget.NewEntry()
	passEntry.SetPlaceHolder("WebUI password")
	passEntry.Password = true
	rememberCheck := widget.NewCheck("Remember on this device (system keyring)", nil)
	rememberCheck.SetChecked(true)
	statusLabel := widget.NewLabel("")
	if prefill != nil {
		if prefill.URL != "" {
			urlEntry.SetText(prefill.URL)
		}
		userEntry.SetText(prefill.Username)
		passEntry.SetText(prefill.Password)
	}
	if note != "" {
		statusLabel.SetText(note)
	}

	creds := func() (*resilio.Client, error) {
		if strings.TrimSpace(urlEntry.Text) == "" ||
			strings.TrimSpace(userEntry.Text) == "" ||
			passEntry.Text == "" {
			return nil, fmt.Errorf("enter server URL, username and password")
		}
		return resilio.NewClient(urlEntry.Text, userEntry.Text, passEntry.Text), nil
	}

	testBtn := widget.NewButton("Test", func() {
		c, err := creds()
		if err != nil {
			statusLabel.SetText(err.Error())
			return
		}
		statusLabel.SetText("Testing...")
		go func() {
			err := c.Login()
			fyne.Do(func() {
				if err != nil {
					statusLabel.SetText("Failed: " + err.Error())
				} else {
					statusLabel.SetText("Login OK — press Save to continue")
				}
			})
		}()
	})

	saveBtn := widget.NewButton("Save", func() {
		c, err := creds()
		if err != nil {
			statusLabel.SetText(err.Error())
			return
		}
		remember := rememberCheck.Checked
		saved := credentials.Creds{
			URL:      strings.TrimSpace(urlEntry.Text),
			Username: strings.TrimSpace(userEntry.Text),
			Password: passEntry.Text,
		}
		statusLabel.SetText("Logging in...")
		go func() {
			if err := c.Login(); err != nil {
				fyne.Do(func() {
					statusLabel.SetText("Failed: " + err.Error())
				})
				return
			}
			// Persist (or clear) the keyring item after a successful
			// login; a keyring failure must not block logging in.
			if remember {
				if err := credentials.Save(saved); err != nil {
					log.Println("resilio-tray: could not save credentials to keyring:", err)
					fyne.Do(func() {
						statusLabel.SetText("Logged in, but saving to the keyring failed: " + err.Error())
					})
				}
			} else if err := credentials.Forget(); err != nil {
				log.Println("resilio-tray: could not clear saved credentials:", err)
			}
			fyne.Do(func() {
				t.mu.Lock()
				t.client = c
				t.status = "Resilio Sync: connecting..."
				t.mu.Unlock()
				t.loginWin.Hide()
				t.refreshMenu()
				t.updateTooltip(t.status)
				t.startPollLoop()
			})
		}()
	})

	cancelBtn := widget.NewButton("Cancel", func() { t.loginWin.Hide() })

	w := t.app.NewWindow("Resilio Login")
	w.Resize(fyne.NewSize(380, 300))
	w.SetContent(container.NewVBox(
		widget.NewLabel("Connect to the Resilio Sync daemon"),
		widget.NewLabel("Server URL"), urlEntry,
		widget.NewLabel("Username"), userEntry,
		widget.NewLabel("Password"), passEntry,
		rememberCheck,
		statusLabel,
		container.NewHBox(testBtn, saveBtn, cancelBtn),
	))
	w.SetCloseIntercept(func() { w.Hide() })
	t.loginWin = w
	w.Show()
}

// startPollLoop begins (or restarts) the stats poller. Each login bumps
// pollGen; loops from earlier logins see the mismatch and exit, so logging
// out and back in never leaves duplicate pollers running.
func (t *trayApp) startPollLoop() {
	t.mu.Lock()
	t.pollGen++
	gen := t.pollGen
	t.mu.Unlock()
	go func() {
		for {
			t.mu.Lock()
			stale := t.pollGen != gen
			t.mu.Unlock()
			if stale {
				return
			}
			t.pollOnce()
			time.Sleep(pollInterval)
		}
	}()
}

// pollOnce performs one status fetch, updates the cached status line and
// pause flag, and refreshes the tray menu.
func (t *trayApp) pollOnce() {
	t.mu.Lock()
	c := t.client
	t.mu.Unlock()
	if c == nil {
		return
	}

	status := "Resilio Sync: unreachable"
	paused := false
	iconState := trayicon.StateError
	folders, err := c.SyncFolders()
	if err != nil {
		// Show the real failure (auth, token, network) instead of a
		// generic "unreachable" so the tray tells us what is wrong.
		status = "Resilio Sync: " + err.Error()
	} else {
		var up, down int64
		var filesLeft, filesDone int
		for _, f := range folders {
			up += f.UpSpeed
			down += f.DownSpeed
			filesLeft += f.QueueDownloadFiles + f.QueueUploadFiles
			filesDone += f.LocalFiles
		}
		if p, err := c.GetPause(); err == nil {
			paused = p
		}
		status = fmt.Sprintf("%s up, %s down", formatSpeed(up), formatSpeed(down))
		if paused {
			status += " (Paused)"
		}
		// The daemon reports no per-folder total, so the percentage is
		// files-on-disk vs files-on-disk-plus-queued. When nothing is
		// queued everything is synced and there is nothing to add.
		if filesLeft > 0 {
			pct := int64(100 * filesDone / (filesDone + filesLeft))
			status += fmt.Sprintf(" · %d files left (%d%% synced)", filesLeft, clampPct(pct))
		}
		switch {
		case paused:
			iconState = trayicon.StatePaused
		case up > 0 && down > 0:
			iconState = trayicon.StateBoth
		case down > 0:
			iconState = trayicon.StateDownload
		case up > 0:
			iconState = trayicon.StateUpload
		default:
			iconState = trayicon.StateIdle
		}
	}

	t.mu.Lock()
	t.status = status
	t.paused = paused
	t.mu.Unlock()
	fyne.Do(func() {
		t.refreshMenu()
		t.updateTrayIcon(iconState)
		t.updateTooltip(status)
	})
}

// updateTooltip applies the live sync status as the tray icon's hover
// tooltip. This is a D-Bus property update (ToolTip + NewToolTipSignal on
// the StatusNotifierItem) — it never touches the menu, so it can run on
// every poll without risking the click race a menu rebuild would cause.
// No-ops when the text is unchanged. Must be called on the UI thread.
func (t *trayApp) updateTooltip(s string) {
	if s == t.tooltip {
		return
	}
	t.tooltip = s
	systray.SetTooltip(s)
}

// updateTrayIcon swaps the tray icon when the badge state changes; a no-op
// when the state is unchanged, so polling doesn't repaint every cycle. Must
// be called on the UI thread (all call sites are inside fyne.Do or menu
// callbacks).
func (t *trayApp) updateTrayIcon(s trayicon.State) {
	if t.iconState == s {
		return
	}
	t.iconState = s
	pngBytes, err := trayicon.Compose(iconPNG, s)
	if err != nil {
		log.Println("resilio-tray: icon compose failed:", err)
		return
	}
	t.desk.SetSystemTrayIcon(fyne.NewStaticResource("icon.png", pngBytes))
}

// togglePause flips the global pause state and refreshes immediately.
func (t *trayApp) togglePause() {
	t.mu.Lock()
	c := t.client
	paused := t.paused
	t.mu.Unlock()
	if c == nil {
		return
	}
	if err := c.SetPause(!paused); err != nil {
		log.Println("resilio-tray: pause toggle failed:", err)
		// Surface the failure in the tray menu instead of silently
		// swallowing it; the next poll will replace it if things recover.
		t.mu.Lock()
		t.status = "Resilio Sync: pause toggle failed — " + err.Error()
		t.mu.Unlock()
		fyne.Do(t.refreshMenu)
		return
	}
	t.pollOnce()
}

// openGUI opens the Resilio WebUI in the default browser.
func (t *trayApp) openGUI() {
	t.mu.Lock()
	c := t.client
	t.mu.Unlock()
	if c == nil {
		return
	}
	url := c.BaseURL() + "/gui/"
	log.Println("resilio-tray: opening", url)
	if err := openBrowser(url); err != nil {
		log.Println("resilio-tray: could not open browser:", err)
	}
}

// openBrowser opens url in the user's default browser. Inside a Flatpak
// sandbox (detected via FLATPAK_ID) the runtime's xdg-open cannot see host
// browsers, so the OpenURI desktop portal is used instead; everywhere else
// it is a plain xdg-open.
func openBrowser(url string) error {
	if os.Getenv("FLATPAK_ID") != "" {
		if err := openBrowserPortal(url); err == nil {
			return nil
		} else {
			log.Println("resilio-tray: OpenURI portal failed, falling back to xdg-open:", err)
		}
	}
	return exec.Command("xdg-open", url).Start()
}

// openBrowserPortal opens url via org.freedesktop.portal.OpenURI, the
// portal-based way for sandboxed applications to launch URIs.
func openBrowserPortal(url string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	// handle_token must be a valid D-Bus object path element (no dashes)
	// and UNIQUE per request: the portal keys its request object by the
	// token, so reusing one makes later calls hit the stale request —
	// they "succeed" but no browser opens (observed live: the second and
	// every later click was silently dropped). UnixNano keeps it unique
	// across rapid clicks. Options dict is a flat a{sv}.
	options := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(
			fmt.Sprintf("resilio_tray_open_browser_%d", time.Now().UnixNano())),
	}
	// OpenURI's signature is (parent_window, uri, options): the URI is the
	// SECOND argument. Passing the URL as parent_window (leaving uri empty)
	// makes the portal reject the request with response code 2 while the
	// D-Bus Call itself still "succeeds" — a silent failure unless you also
	// watch the Request's Response signal. Keep the empty parent_window
	// first and the URL second.
	// OpenURI returns a request object immediately; the actual browser
	// launch is asynchronous, which is exactly what we want here.
	call := obj.Call("org.freedesktop.portal.OpenURI.OpenURI", 0, "", url, options)
	return call.Err
}

// clampPct keeps a percentage inside 0..100.
func clampPct(v int64) int64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// formatSpeed renders bytes-per-second the way the Resilio macOS tray does.
func formatSpeed(bps int64) string {
	switch {
	case bps < 1024:
		return fmt.Sprintf("%d B/s", bps)
	case bps < 1024*1024:
		return fmt.Sprintf("%.1f KB/s", float64(bps)/1024)
	default:
		return fmt.Sprintf("%.1f MB/s", float64(bps)/(1024*1024))
	}
}