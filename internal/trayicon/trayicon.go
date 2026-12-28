// Package trayicon composites small status badges onto the base tray icon
// at runtime, so the panel icon reflects the sync state without shipping a
// separate full icon per state.
//
// Badges are pre-rendered transparent overlays (see scripts/gen_badges.py)
// the same size as the base icon, with the circle already positioned in the
// bottom-right corner, so composing is a plain alpha-over draw. Badges must
// match the base icon's dimensions exactly; Compose errors on a mismatch
// rather than silently drawing a mispositioned badge.
package trayicon

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

//go:embed badges/*.png
var badges embed.FS

// State is the sync state reflected by the tray icon badge.
type State int

const (
	StateIdle     State = iota // no badge: logged out, or nothing transferring
	StatePaused                // syncing globally paused
	StateDownload              // downloading only
	StateUpload                // uploading only
	StateBoth                  // downloading and uploading
	StateError                 // daemon unreachable / auth failure
)

// badgeFile maps a state to its embedded badge overlay; StateIdle has none.
func (s State) badgeFile() (string, bool) {
	switch s {
	case StatePaused:
		return "badges/paused.png", true
	case StateDownload:
		return "badges/down.png", true
	case StateUpload:
		return "badges/up.png", true
	case StateBoth:
		return "badges/both.png", true
	case StateError:
		return "badges/error.png", true
	default:
		return "", false
	}
}

// Compose returns the base icon PNG with the badge for s overlaid in the
// bottom-right corner. StateIdle returns the base PNG unchanged.
func Compose(basePNG []byte, s State) ([]byte, error) {
	file, ok := s.badgeFile()
	if !ok {
		return basePNG, nil
	}
	badgePNG, err := badges.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("trayicon: read badge: %w", err)
	}
	base, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return nil, fmt.Errorf("trayicon: decode base icon: %w", err)
	}
	badge, err := png.Decode(bytes.NewReader(badgePNG))
	if err != nil {
		return nil, fmt.Errorf("trayicon: decode badge: %w", err)
	}
	b := base.Bounds()
	if badge.Bounds() != b {
		return nil, fmt.Errorf("trayicon: badge %s is %dx%d but base icon is %dx%d; "+
			"regenerate badges with scripts/gen_badges.py",
			file, badge.Bounds().Dx(), badge.Bounds().Dy(), b.Dx(), b.Dy())
	}
	out := image.NewRGBA(b)
	draw.Draw(out, b, base, b.Min, draw.Src)
	draw.Draw(out, b, badge, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, fmt.Errorf("trayicon: encode: %w", err)
	}
	return buf.Bytes(), nil
}