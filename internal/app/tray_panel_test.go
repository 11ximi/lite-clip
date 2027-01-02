package app

import (
	"testing"

	"github.com/11ximi/lite-ui/trayui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

func clipTrayRow(t *testing.T, p trayui.Panel, key string) trayui.Row {
	t.Helper()
	for _, sec := range p.Sections {
		for _, row := range sec.Rows {
			if row.Key == key {
				return row
			}
		}
	}
	t.Fatalf("tray panel row %q missing", key)
	return trayui.Row{}
}

func TestTrayPanelReflectsPauseAndActions(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	dir := t.TempDir()
	clipStore := clip.NewStore(dir, 500)
	a := New(clipStore, settings.NewStore(dir), settings.Default())
	a.Settings.Hotkey = "Alt+C"
	var shown, settingsShown, quit int
	a.ShowPanel = func() { shown++ }
	a.ShowSettingsWindow = func() { settingsShown++ }
	a.Quit = func() { quit++ }

	p := a.TrayPanel()
	show := clipTrayRow(t, p, "show")
	if show.Label != i18n.T("Show window") || show.Hint != "Alt+C" {
		t.Fatalf("show row wrong: %+v", show)
	}
	show.OnClick()
	if shown != 1 {
		t.Fatalf("show clicks = %d", shown)
	}
	pause := clipTrayRow(t, p, "pause")
	if pause.Label != i18n.T("Pause recording") {
		t.Fatalf("pause row wrong: %+v", pause)
	}
	pause.OnClick()
	if !a.Paused.Peek() {
		t.Fatal("pause action did not pause recording")
	}
	if got := a.TrayPanel(); clipTrayRow(t, got, "pause").Label != i18n.T("Resume recording") {
		t.Fatal("panel did not reflect paused state")
	}
	for _, sec := range p.Sections {
		for _, row := range sec.Rows {
			if row.Key == "clear-unpinned" {
				t.Fatal("clear unpinned should stay out of the tray panel")
			}
		}
	}
	settingsRow := clipTrayRow(t, p, "settings")
	if settingsRow.Label != i18n.T("Settings…") {
		t.Fatalf("settings row label = %q", settingsRow.Label)
	}
	settingsRow.OnClick()
	if settingsShown != 1 {
		t.Fatalf("settings clicks = %d", settingsShown)
	}
	clipTrayRow(t, p, "quit").OnClick()
	if quit != 1 {
		t.Fatalf("quit clicks = %d", quit)
	}
}
