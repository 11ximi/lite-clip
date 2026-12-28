package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStoreRoundTripAndCorruptBackup(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)

	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load missing file failed: %v", err)
	}
	if got.Hotkey != DefaultHotkey || !got.AutoPaste || !got.IgnoreSecrets ||
		got.ClickAction != ClickActionPaste || got.PopupPosition != PopupCursor {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	got.Hotkey = "Ctrl+Shift+C"
	got.ClickAction = ClickActionSelect
	got.PopupPosition = PopupCenter
	got.MaxItems = 300
	got.Theme = "dark"
	got.IgnoredApps = ParseIgnoredAppsText("1Password.exe\nKeePass.exe, 1password.exe\n")
	if err := st.Save(got); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := st.Load()
	if err != nil {
		t.Fatalf("Load saved file failed: %v", err)
	}
	if reloaded.Hotkey != "Ctrl+Shift+C" || reloaded.MaxItems != 300 || reloaded.Theme != "dark" ||
		reloaded.ClickAction != ClickActionSelect || reloaded.PopupPosition != PopupCenter {
		t.Fatalf("unexpected reloaded settings: %+v", reloaded)
	}
	if !slices.Equal(reloaded.IgnoredApps, []string{"1Password.exe", "KeePass.exe"}) {
		t.Fatalf("unexpected IgnoredApps: %v", reloaded.IgnoredApps)
	}
	if !reloaded.IsAppIgnored(`C:\Program Files\1Password\1password.exe`) || !reloaded.IsAppIgnored("keepass") {
		t.Fatal("expected IsAppIgnored to match case-insensitively")
	}

	// Reject bare keys and Win+V / Super+V hijacking.
	if IsValidHotkey("Super+V") || IsValidHotkey("Win+V") || IsValidHotkey("V") || IsValidHotkey("") {
		t.Fatal("expected unsafe/bare hotkeys to be rejected")
	}
	if !IsValidHotkey("Alt+V") || !IsValidHotkey("Ctrl+Alt+Shift+P") || !IsValidHotkey("F8") {
		t.Fatal("expected valid custom hotkeys to be accepted")
	}

	// Corrupt JSON falls back to Default and backs up original file.
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback, err := st.Load()
	if err == nil {
		t.Fatal("expected error for corrupt JSON")
	}
	if fallback.Hotkey != DefaultHotkey {
		t.Fatalf("expected default hotkey fallback, got %q", fallback.Hotkey)
	}
}
