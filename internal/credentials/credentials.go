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
	"log"

	"github.com/zalando/go-keyring"
)

const (
	service = "resilio-tray"
	account = "resilio"

	// legacyService is the keyring service name used before the project
	// was renamed away from "stray-test". Load() transparently migrates
	// items found there to the current service name.
	legacyService = "stray-test"
)

// Creds is the set of connection settings we persist.
type Creds struct {
	URL      string
	Username string
	Password string
}

// Load returns the stored credentials, if any. A missing item, an
// unreadable keyring, or a corrupt blob all yield (Creds{}, false).
// Items stored under the pre-rename service name are migrated on first
// read: they are re-saved under the current service and deleted from the
// old one, so users never have to log in again after an upgrade.
func Load() (Creds, bool) {
	if c, ok := loadFrom(service); ok {
		return c, true
	}
	if c, ok := loadFrom(legacyService); ok {
		log.Printf("credentials: migrating keyring item from legacy service %q", legacyService)
		if err := Save(c); err == nil {
			_ = keyring.Delete(legacyService, account)
		}
		return c, true
	}
	return Creds{}, false
}

// loadFrom reads and validates the keyring item for the given service.
func loadFrom(service string) (Creds, bool) {
	s, err := keyring.Get(service, account)
	if err != nil {
		// A missing item is normal (first run); anything else means the
		// keyring itself is unreachable (locked session, or a Flatpak
		// sandbox without org.freedesktop.secrets D-Bus access) — say so
		// instead of silently pretending there are no credentials.
		if !errors.Is(err, keyring.ErrNotFound) {
			log.Printf("credentials: keyring unavailable: %v", err)
		}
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