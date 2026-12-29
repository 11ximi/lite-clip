// Package settings manages Lite Clip's persisted user preferences using
// github.com/11ximi/lite-kit/atomicfile.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ximi/lite-kit/atomicfile"
	kiti18n "github.com/11ximi/lite-kit/i18n"
	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/11ximi/lite-ui/tokens"
)

const (
	DefaultHotkey        = "Alt+V"
	DefaultMaxItems      = 500
	DefaultRetentionDays = 30
	settingsMaxBytes     = 1 << 20

	ClickActionPaste  = "paste"
	ClickActionSelect = "select"

	PopupCursor = "cursor"
	PopupCenter = "center"
	PopupLast   = "last"
)

// HotkeyPresets lists safe, non-Win+V default suggestions.
var HotkeyPresets = []string{
	"Alt+V",
	"Alt+Shift+V",
	"Ctrl+Alt+V",
	"Alt+C",
}

// MaxItemPresets lists selectable unpinned history retention limits.
var MaxItemPresets = []int{100, 300, 500, 1000}

// RetentionDayPresets lists selectable TTL values in days (0 = never expire).
var RetentionDayPresets = []int{7, 30, 90, 0}

// DefaultIgnoredApps lists common password managers ignored out of the box.
var DefaultIgnoredApps = []string{
	"1Password.exe",
	"KeePass.exe",
	"KeePassXC.exe",
	"Bitwarden.exe",
	"Enpass.exe",
	"LastPass.exe",
}

// Settings holds persisted application preferences.
type Settings struct {
	Theme                string   `json:"theme"`
	AccentColor          string   `json:"accentColor"`
	FontFamily           string   `json:"fontFamily"`
	WindowMaterial       string   `json:"windowMaterial"`
	MaterialOpacity      float64  `json:"materialOpacity"`
	Language             string   `json:"language"`
	Hotkey               string   `json:"hotkey"`
	ClickAction          string   `json:"clickAction"`
	PopupPosition        string   `json:"popupPosition"`
	AutoPaste            bool     `json:"autoPaste"`
	HideOnBlur           bool     `json:"hideOnBlur"`
	MaxItems             int      `json:"maxItems"`
	RetentionDays        int      `json:"retentionDays"`
	IgnoreSecrets        bool     `json:"ignoreSecrets"`
	IgnoreSelectionNoise bool     `json:"ignoreSelectionNoise"`
	IgnoredApps          []string `json:"ignoredApps"`
	LaunchAtStartup      bool     `json:"launchAtStartup"`
	StartMinimized       bool     `json:"startMinimized"`
	AutoCheckUpdates     bool     `json:"autoCheckUpdates"`
	AutoInstallUpdates   bool     `json:"autoInstallUpdates"`
}

// Default returns clean initial preferences.
func Default() Settings {
	return Settings{
		Theme:                "system",
		WindowMaterial:       tokens.MaterialGlass,
		MaterialOpacity:      tokens.MaterialDefaultOpacity,
		Language:             kiti18n.System,
		Hotkey:               DefaultHotkey,
		ClickAction:          ClickActionPaste,
		PopupPosition:        PopupCursor,
		AutoPaste:            true,
		HideOnBlur:           true,
		MaxItems:             DefaultMaxItems,
		RetentionDays:        DefaultRetentionDays,
		IgnoreSecrets:        true,
		IgnoreSelectionNoise: true,
		IgnoredApps:          append([]string(nil), DefaultIgnoredApps...),
		AutoCheckUpdates:     true,
		AutoInstallUpdates:   false,
	}
}

// IsValidHotkey reports whether acc is a safe, non-empty global accelerator
// that does not hijack Windows' built-in Win+V shortcut.
func IsValidHotkey(acc string) bool {
	s := strings.TrimSpace(acc)
	if s == "" || len(s) > 48 {
		return false
	}
	lower := strings.ToLower(s)
	if lower == "super+v" || lower == "win+v" || lower == "meta+v" {
		return false
	}
	// Accept either a modifier+key combo or a standalone function key (F1..F24).
	if strings.Contains(s, "+") {
		parts := strings.Split(s, "+")
		if len(parts) < 2 {
			return false
		}
		for _, p := range parts {
			if strings.TrimSpace(p) == "" {
				return false
			}
		}
		return true
	}
	if len(s) >= 2 && (s[0] == 'F' || s[0] == 'f') {
		for _, ch := range s[1:] {
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	return false
}

// NormalizeClickAction returns a canonical click behavior ("paste" or "select").
func NormalizeClickAction(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), ClickActionSelect) {
		return ClickActionSelect
	}
	return ClickActionPaste
}

// NormalizePopupPosition returns a canonical popup placement ("cursor", "center", or "last").
func NormalizePopupPosition(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case PopupCenter:
		return PopupCenter
	case PopupLast:
		return PopupLast
	default:
		return PopupCursor
	}
}

// Normalize clamps and validates all fields to safe canonical values.
func (s Settings) Normalize() Settings {
	s.Theme = kittheme.Normalize(s.Theme)
	s.AccentColor = kittheme.NormalizeAccent(s.AccentColor)
	if !kittheme.ValidFontFamily(s.FontFamily) {
		s.FontFamily = ""
	}
	s.WindowMaterial = tokens.NormalizeMaterial(s.WindowMaterial)
	s.MaterialOpacity = tokens.ClampMaterialOpacity(s.MaterialOpacity)
	s.Language = kiti18n.NormalizeSetting(s.Language)
	s.Hotkey = strings.TrimSpace(s.Hotkey)
	if !IsValidHotkey(s.Hotkey) {
		s.Hotkey = DefaultHotkey
	}
	s.ClickAction = NormalizeClickAction(s.ClickAction)
	s.PopupPosition = NormalizePopupPosition(s.PopupPosition)
	if s.MaxItems < 50 {
		s.MaxItems = DefaultMaxItems
	}
	if s.MaxItems > 5000 {
		s.MaxItems = 5000
	}
	if s.RetentionDays < 0 {
		s.RetentionDays = 0
	}
	if s.RetentionDays > 3650 {
		s.RetentionDays = 3650
	}
	s.IgnoredApps = CleanIgnoredApps(s.IgnoredApps)
	return s
}

// CleanIgnoredApps trims, deduplicates (case-insensitively), and drops empty entries.
func CleanIgnoredApps(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		key := strings.ToLower(v)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	return out
}

// ParseIgnoredAppsText splits newline- or comma-separated process names.
func ParseIgnoredAppsText(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	return CleanIgnoredApps(fields)
}

// IsAppIgnored reports whether procName matches any configured ignored process.
func (s Settings) IsAppIgnored(procName string) bool {
	p := strings.TrimSpace(procName)
	if p == "" {
		return false
	}
	base := filepath.Base(strings.ReplaceAll(p, `\`, "/"))
	for _, entry := range s.IgnoredApps {
		if strings.EqualFold(entry, p) || strings.EqualFold(entry, base) {
			return true
		}
		if strings.EqualFold(strings.TrimSuffix(entry, ".exe"), strings.TrimSuffix(base, ".exe")) {
			return true
		}
	}
	return false
}

// Store persists Settings to <dir>/settings.json.
type Store struct {
	path string
}

// NewStore returns a Store storing settings under dir.
func NewStore(dir string) *Store {
	return &Store{path: filepath.Join(dir, "settings.json")}
}

// Load reads Settings from disk, falling back to Default() on missing or corrupt files.
func (st *Store) Load() (Settings, error) {
	if st == nil || st.path == "" {
		return Default(), nil
	}
	data, err := atomicfile.ReadLimited(st.path, settingsMaxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	s := Default()
	if err := json.Unmarshal(data, &s); err != nil {
		_, _ = atomicfile.BackupCorrupt(st.path)
		return Default(), err
	}
	return s.Normalize(), nil
}

// Save atomically writes Settings to disk.
func (st *Store) Save(s Settings) error {
	if st == nil || st.path == "" {
		return nil
	}
	return atomicfile.WriteJSON(st.path, s.Normalize(), 0o600)
}
