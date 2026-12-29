package app

import (
	"testing"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

func TestPrepareForShowSelectsNewestEntry(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	dir := t.TempDir()
	a := New(clip.NewStore(dir, 500), settings.NewStore(dir), settings.Default())
	a.RecordText("first", "Code.exe")
	a.RecordText("second", "Code.exe")
	oldest := a.SelectedID.Peek()
	a.RecordText("third", "Code.exe")
	// Simulate the user having selected an older entry before hiding the panel.
	a.SelectedID.Set(oldest)
	if got := a.SelectedID.Peek(); got != oldest {
		t.Fatalf("precondition selected = %q, want %q", got, oldest)
	}
	a.PrepareForShow()
	items := a.Store.Filter("", clip.FilterAll)
	if len(items) != 3 {
		t.Fatalf("store size = %d, want 3", len(items))
	}
	if got := a.SelectedID.Peek(); got != items[0].ID {
		t.Fatalf("PrepareForShow selected = %q, want newest %q (%q)", got, items[0].ID, items[0].Text)
	}
	if items[0].Text != "third" {
		t.Fatalf("newest entry = %q, want third", items[0].Text)
	}
	// Search/filter state is reset as well, so the newest entry is visible.
	a.Query.Set("second")
	a.Filter.Set(clip.FilterText)
	a.SelectedID.Set(oldest)
	a.PrepareForShow()
	if a.Query.Peek() != "" || a.Filter.Peek() != clip.FilterAll {
		t.Fatalf("query/filter not reset: %q %q", a.Query.Peek(), a.Filter.Peek())
	}
	if got := a.SelectedID.Peek(); got != items[0].ID {
		t.Fatalf("after filtered show selected = %q, want newest %q", got, items[0].ID)
	}
}
