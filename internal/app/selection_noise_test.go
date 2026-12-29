package app

import (
	"testing"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

func TestBorderNoiseRestoresPreviousClipboard(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	dir := t.TempDir()
	a := New(clip.NewStore(dir, 500), settings.NewStore(dir), settings.Default())
	var wroteText, wroteHTML string
	a.WriteText = func(s string) { wroteText, wroteHTML = s, "" }
	a.WriteHTML = func(text, html string) { wroteText, wroteHTML = text, html }

	if !a.RecordTextWithHTML("important content", "<b>important content</b>", "Chat.exe") {
		t.Fatal("expected real content to be recorded")
	}
	if a.RecordTextWithHTML("-------", "", "Chat.exe") {
		t.Fatal("border noise must not be recorded")
	}
	if wroteText != "important content" || wroteHTML != "<b>important content</b>" {
		t.Fatalf("previous clipboard not restored: text=%q html=%q", wroteText, wroteHTML)
	}
	if a.Store.Count() != 1 {
		t.Fatalf("history count = %d, want 1", a.Store.Count())
	}

	// Disabling the guard records the text normally.
	a.Settings.IgnoreSelectionNoise = false
	if !a.RecordTextWithHTML("-------", "", "Chat.exe") {
		t.Fatal("noise should be recorded when guard disabled")
	}
	if a.Store.Count() != 2 {
		t.Fatalf("history count = %d, want 2", a.Store.Count())
	}
}

func TestBorderNoiseWithoutHistoryIsSkipped(t *testing.T) {
	dir := t.TempDir()
	a := New(clip.NewStore(dir, 500), settings.NewStore(dir), settings.Default())
	wrote := 0
	a.WriteText = func(string) { wrote++ }
	if a.RecordTextWithHTML("=======", "", "Chat.exe") {
		t.Fatal("border noise must not be recorded")
	}
	if wrote != 0 || a.Store.Count() != 0 {
		t.Fatalf("unexpected restore: writes=%d count=%d", wrote, a.Store.Count())
	}
}
