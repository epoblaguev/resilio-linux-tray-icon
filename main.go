// stray-test is a KDE system-tray application built with Go + Fyne.
//
// On startup the tray menu contains a single "Login" item. Logging in with
// the Resilio Sync daemon's WebUI credentials (kept in memory only for now)
// reveals the rest of the menu: a live upload/download status line, plus
// "Open" (status window) and "Close" (quit).
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"stray-test/internal/resilio"
)

//go:embed assets/icon.png
var iconPNG []byte

const pollInterval = 2 * time.Second

// trayApp holds the tray application state. The Resilio client and status
// line are guarded by mu because the poller runs on its own goroutine.
type trayApp struct {
	app  fyne.App
	desk desktop.App

	mu     sync.Mutex
	client *resilio.Client
	status string
	paused bool

	win      fyne.Window // status window, created once, hidden/shown
	loginWin fyne.Window // login dialog, created on first use
}

func main() {
	a := app.NewWithID("com.example.stray-test")
	icon := fyne.NewStaticResource("icon.png", iconPNG)
	a.SetIcon(icon)

	desk, ok := a.(desktop.App)
	if !ok {
		log.Println("stray-test: not running on a desktop platform; exiting")
		return
	}
	t := &trayApp{app: a, desk: desk, status: "Resilio Sync: not logged in"}

	// The status window behind the tray's "Open" item.
	w := a.NewWindow("Stray Test")
	w.Resize(fyne.NewSize(420, 320))
	output := widget.NewMultiLineEntry()
	output.Wrapping = fyne.TextWrapWord
	output.SetPlaceHolder("Text will appear here...")
	sayHello := widget.NewButton("Say Hello", func() {
		output.SetText(strings.TrimSpace(output.Text + "\nHello from the tray app!"))
	})
	clearBtn := widget.NewButton("Clear", func() { output.SetText("") })
	w.SetContent(container.NewBorder(
		widget.NewLabel("Stray Test — a tray app skeleton"),
		nil, nil, nil,
		container.NewVBox(output, container.NewHBox(sayHello, clearBtn)),
	))
	w.SetCloseIntercept(func() { w.Hide() })
	t.win = w

	t.desk.SetSystemTrayIcon(icon)
	t.refreshMenu()

	log.Println("Stray Test running: tray icon registered; use the menu to Log in.")
	a.Run()
}

// refreshMenu rebuilds the whole tray menu. Fyne menu items are immutable,
// so rebuilding is the supported way to reflect state changes.
func (t *trayApp) refreshMenu() {
	t.mu.Lock()
	loggedIn := t.client != nil
	status := t.status
	paused := t.paused
	t.mu.Unlock()

	var items []*fyne.MenuItem
	if !loggedIn {
		items = append(items, fyne.NewMenuItem("Login", func() {
			fyne.Do(t.showLogin)
		}))
	} else {
		pauseLabel := "Pause Syncing"
		if paused {
			pauseLabel = "Resume Syncing"
		}
		items = append(items,
			fyne.NewMenuItem("Open GUI", func() { go t.openGUI() }),
			&fyne.MenuItem{Label: status, Disabled: true},
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem(pauseLabel, func() { go t.togglePause() }),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Open", func() {
				fyne.Do(func() {
					t.win.Show()
					t.win.RequestFocus()
				})
			}),
			fyne.NewMenuItem("Close", func() {
				log.Println("Close requested from tray menu — quitting")
				t.app.Quit()
			}),
		)
	}
	t.desk.SetSystemTrayMenu(fyne.NewMenu("Stray Test", items...))
}

// showLogin opens the login dialog: URL/username/password fields with Test,
// Save and Cancel buttons. Credentials live in memory only for now.
func (t *trayApp) showLogin() {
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
	statusLabel := widget.NewLabel("")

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
		statusLabel.SetText("Logging in...")
		go func() {
			if err := c.Login(); err != nil {
				fyne.Do(func() {
					statusLabel.SetText("Failed: " + err.Error())
				})
				return
			}
			fyne.Do(func() {
				t.mu.Lock()
				t.client = c
				t.status = "Resilio Sync: connecting..."
				t.mu.Unlock()
				t.loginWin.Hide()
				t.refreshMenu()
				go t.pollLoop()
			})
		}()
	})

	cancelBtn := widget.NewButton("Cancel", func() { t.loginWin.Hide() })

	w := t.app.NewWindow("Resilio Login")
	w.Resize(fyne.NewSize(380, 260))
	w.SetContent(container.NewVBox(
		widget.NewLabel("Connect to the Resilio Sync daemon"),
		widget.NewLabel("Server URL"), urlEntry,
		widget.NewLabel("Username"), userEntry,
		widget.NewLabel("Password"), passEntry,
		statusLabel,
		container.NewHBox(testBtn, saveBtn, cancelBtn),
	))
	w.SetCloseIntercept(func() { w.Hide() })
	t.loginWin = w
	w.Show()
}

// pollLoop fetches transfer stats every pollInterval until the app goes
// away.
func (t *trayApp) pollLoop() {
	for {
		t.pollOnce()
		time.Sleep(pollInterval)
	}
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
	}

	t.mu.Lock()
	t.status = status
	t.paused = paused
	t.mu.Unlock()
	fyne.Do(t.refreshMenu)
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
		log.Println("stray-test: pause toggle failed:", err)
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
	log.Println("stray-test: opening", url)
	if err := exec.Command("xdg-open", url).Start(); err != nil {
		log.Println("stray-test: could not open browser:", err)
	}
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