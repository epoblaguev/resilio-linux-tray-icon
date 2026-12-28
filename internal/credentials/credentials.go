// Package credentials stores the Resilio WebUI connection settings in the
// system keyring (Secret Service API over D-Bus; on KDE this is KWallet).
//
// Nothing is written to disk in plain text: the whole {URL, username,
// password} blob lives as one encrypted keyring item. If no keyring is
// available (locked session, headless), Load returns false and the app
// simply stays in memory-only mode — it never falls back to a file.
package credentials

import (
	"encoding/json"
	"errors"

	"github.com/zalando/go-keyring"
)

const (
	service = "stray-test"
	account = "resilio"
)

// Creds is the set of connection settings we persist.
type Creds struct {
	URL      string
	Username string
	Password string
}

// Load returns the stored credentials, if any. A missing item, an
// unreadable keyring, or a corrupt blob all yield (Creds{}, false).
func Load() (Creds, bool) {
	s, err := keyring.Get(service, account)
	if err != nil {
		return Creds{}, false
	}
	var c Creds
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		return Creds{}, false
	}
	if c.URL == "" || c.Username == "" || c.Password == "" {
		return Creds{}, false
	}
	return c, true
}

// Save stores the credentials in the keyring, replacing any previous item.
func Save(c Creds) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return keyring.Set(service, account, string(b))
}

// Forget deletes the stored credentials. Deleting a missing item is not
// an error.
func Forget() error {
	err := keyring.Delete(service, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}