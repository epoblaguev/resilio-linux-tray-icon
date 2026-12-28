// Package resilio implements a minimal client for the Resilio Sync local
// daemon WebUI API.
//
// The daemon's local API is undocumented but stable in practice:
//
//   - every request is authenticated with HTTP Basic (WebUI credentials)
//   - a session token is fetched from GET /gui/token.html after login
//   - data actions are plain JSON: GET /gui/?token=...&action=...
//
// A 401 means the credentials are wrong; a 400 on an action means the
// session token expired and must be refreshed.
package resilio

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Folder is one synced folder as reported by the getsyncfolders action.
// Field names verified against a live daemon response.
type Folder struct {
	Name               string `json:"name"`
	UpSpeed            int64  `json:"up_speed"`
	DownSpeed          int64  `json:"down_speed"`
	Paused             bool   `json:"paused"`
	Indexing           bool   `json:"indexing"`
	QueueDownloadFiles int    `json:"queue_download_files"`
	QueueUploadFiles   int    `json:"queue_upload_files"`
	QueueDownloadSize  int64  `json:"queue_download_size"`
	QueueUploadSize    int64  `json:"queue_upload_size"`
	LocalFiles         int    `json:"local_files"`
	LocalSize          int64  `json:"local_size"`
	Size               int64  `json:"size"`
}

// Client talks to a single Resilio Sync daemon. It is not safe for
// concurrent use; callers should serialize access (the tray app polls from
// one goroutine only).
type Client struct {
	baseURL  string
	username string
	password string

	http   *http.Client
	token  string
	cookie string
}

// NewClient returns a client for the daemon at baseURL with the given
// WebUI credentials.
func NewClient(baseURL, username, password string) *Client {
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		username: username,
		password: password,
		http:     &http.Client{Timeout: 10 * time.Second},
	}
}

// tokenRE extracts the session token from the /gui/token.html page, which
// embeds it in a <div id="token">. tokenREAny is a looser fallback in case
// the daemon's markup changes.
var tokenRE = regexp.MustCompile(`(?s)<div[^>]*\bid="token"[^>]*>([^<]*)</div>`)
var tokenREAny = regexp.MustCompile(`(?s)<div[^>]*>\s*([^<\s][^<]*?)\s*</div>`)

// Login authenticates with the stored credentials and caches the session
// token. A wrong password surfaces as an authentication error.
func (c *Client) Login() error {
	body, err := c.get("/gui/token.html?t=0")
	if err != nil {
		return err
	}
	m := tokenRE.FindStringSubmatch(body)
	if m == nil {
		m = tokenREAny.FindStringSubmatch(body)
	}
	if m == nil {
		return fmt.Errorf("resilio: unexpected login response (no token found)")
	}
	c.token = strings.TrimSpace(m[1])
	if c.token == "" {
		return fmt.Errorf("resilio: unexpected login response (empty token)")
	}
	return nil
}

// SyncFolders returns per-folder transfer statistics.
func (c *Client) SyncFolders() ([]Folder, error) {
	body, err := c.doAction("getsyncfolders", "&discovery=1")
	if err != nil {
		return nil, err
	}
	var out struct {
		Folders []Folder `json:"folders"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return nil, fmt.Errorf("resilio: bad JSON from daemon: %w", err)
	}
	return out.Folders, nil
}

// actionURL builds the path of a WebUI action request (get() prepends the
// base URL — it must NOT be included here, or the URL gets doubled). The
// daemon's own frontend appends a cache-busting millisecond timestamp (t=),
// so we do too.
func (c *Client) actionURL(action, extra string) string {
	return "/gui/?token=" + url.QueryEscape(c.token) + "&action=" + action + extra +
		"&t=" + strconv.FormatInt(time.Now().UnixMilli(), 10)
}

// doAction performs an action GET, logging in first if needed and
// re-logging in once if the daemon rejects the session (400 = expired
// token, 401 = stale session, e.g. after a daemon restart).
func (c *Client) doAction(action, extra string) (string, error) {
	if c.token == "" {
		if err := c.Login(); err != nil {
			return "", err
		}
	}
	body, err := c.get(c.actionURL(action, extra))
	if err == nil {
		return body, nil
	}
	msg := err.Error()
	if !strings.Contains(msg, "status 400") &&
		!strings.Contains(msg, "status 401") &&
		!strings.Contains(msg, "authentication failed") {
		return "", err
	}
	// Session rejected: re-login once and retry.
	if lerr := c.Login(); lerr != nil {
		return "", lerr
	}
	return c.get(c.actionURL(action, extra))
}

// get performs an authenticated GET, returning the body. Non-200 responses
// become errors so retry logic can inspect them via the message.
func (c *Client) get(path string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.username, c.password)
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if v := resp.Header.Get("Set-Cookie"); v != "" {
		c.cookie = strings.SplitN(v, ";", 2)[0]
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return string(body), nil
	case http.StatusUnauthorized:
		return "", fmt.Errorf("resilio: authentication failed (check WebUI username/password)")
	default:
		return "", fmt.Errorf("resilio: daemon returned status %d", resp.StatusCode)
	}
}

// BaseURL returns the daemon URL this client talks to (without trailing
// slash), e.g. for opening the WebUI in a browser.
func (c *Client) BaseURL() string { return c.baseURL }

// GetPause reports whether syncing is globally paused.
//
// Verified response shape from a live daemon (action=pause):
//
//	{"status":200,"value":{"allowed":true,"sources":[1]}}   // paused
//	{"status":200,"value":{"allowed":true,"sources":[]}}    // running
//
// Syncing is paused exactly when value.sources is non-empty.
func (c *Client) GetPause() (bool, error) {
	body, err := c.doAction("pause", "")
	if err != nil {
		return false, err
	}
	var out struct {
		Status int `json:"status"`
		Value  struct {
			Allowed bool  `json:"allowed"`
			Sources []int `json:"sources"`
		} `json:"value"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		return false, fmt.Errorf("resilio: bad JSON from pause action: %w", err)
	}
	if out.Status != http.StatusOK {
		return false, fmt.Errorf("resilio: pause action returned status %d", out.Status)
	}
	return len(out.Value.Sources) > 0, nil
}

// SetPause pauses (paused=true) or resumes (paused=false) syncing globally.
func (c *Client) SetPause(paused bool) error {
	value := "false"
	if paused {
		value = "true"
	}
	// The WebUI frontend uses action=setpause for this; action=pause only
	// reads state. (Observed from the daemon's own GUI traffic.)
	_, err := c.doAction("setpause", "&allowed=true&value="+value)
	return err
}