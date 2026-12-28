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
	"regexp"
	"strings"
	"time"
)

// Folder is one synced folder as reported by the getsyncfolders action.
type Folder struct {
	Name               string `json:"name"`
	UpSpeed            int64  `json:"up_speed"`
	DownSpeed          int64  `json:"down_speed"`
	Paused             bool   `json:"paused"`
	Indexing           bool   `json:"indexing"`
	QueueDownloadFiles int    `json:"queue_download_files"`
	QueueUploadFiles   int    `json:"queue_upload_files"`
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
// embeds it in a <div>.
var tokenRE = regexp.MustCompile(`(?s)<div[^>]*>\s*([^<\s][^<]*?)\s*</div>`)

// Login authenticates with the stored credentials and caches the session
// token. A wrong password surfaces as an authentication error.
func (c *Client) Login() error {
	body, err := c.get("/gui/token.html?t=0")
	if err != nil {
		return err
	}
	m := tokenRE.FindStringSubmatch(body)
	if m == nil {
		return fmt.Errorf("resilio: unexpected login response (no token found)")
	}
	c.token = m[1]
	return nil
}

// SyncFolders returns per-folder transfer statistics, refreshing the
// session token once if the daemon reports it as expired.
func (c *Client) SyncFolders() ([]Folder, error) {
	if c.token == "" {
		if err := c.Login(); err != nil {
			return nil, err
		}
	}
	folders, err := c.folders()
	if err != nil && strings.Contains(err.Error(), "status 400") {
		// Token expired: re-login once and retry.
		if lerr := c.Login(); lerr != nil {
			return nil, lerr
		}
		folders, err = c.folders()
	}
	if err != nil {
		return nil, err
	}
	return folders, nil
}

func (c *Client) folders() ([]Folder, error) {
	body, err := c.get("/gui/?token=" + c.token + "&action=getsyncfolders&discovery=1")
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