package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	kitupdater "github.com/11ximi/lite-kit/updater"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

type fakeUpdateProvider struct {
	enabled bool
	cand    *kitupdater.Candidate
}

func (p *fakeUpdateProvider) Enabled() bool      { return p.enabled }
func (p *fakeUpdateProvider) RolledBack() string { return "" }
func (p *fakeUpdateProvider) Check(context.Context) (*kitupdater.Candidate, error) {
	return p.cand, nil
}

func TestMainPanelCardStreamAndDetailFlow(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	dir := t.TempDir()
	clipStore := clip.NewStore(dir, 500)
	settingsStore := settings.NewStore(dir)
	cfg := settings.Default()

	a := New(clipStore, settingsStore, cfg)
	a.InstalledList = func() []string { return []string{"Segoe UI", "Consolas"} }
	a.Updates = NewUpdateController(a, &fakeUpdateProvider{enabled: false}, "0.1.0", "amd64", nil)
	a.SeedDemo()

	var pastedText string
	var pastedHTML string
	var pastedFiles []string
	var pasteTriggered int
	var hideCount int
	var settingsOpened int
	var seq uint32 = 10
	a.GetClipSeq = func() uint32 { return seq }
	a.WriteText = func(s string) { seq++; pastedText = s }
	a.WriteHTML = func(text, html string) { seq++; pastedText, pastedHTML = text, html }
	a.WriteFiles = func(paths []string) error { seq++; pastedFiles = paths; return nil }
	a.AfterPaste = func() { pasteTriggered++ }
	a.HidePanel = func() { hideCount++ }
	a.ShowSettingsWindow = func() { settingsOpened++ }

	tt := ui.NewTesterWith(a.View, 420, 580, ui.TesterOptions{Dark: true})
	defer tt.Close()
	tt.SetVibrancy(true)
	tt.Frame()

	// Recording a new item updates cards immediately.
	if !a.RecordText("brand-new-top-item", "Code.exe") {
		t.Fatal("expected new item to record")
	}
	tt.Frame()
	if !tt.HasText("brand-new-top-item") {
		t.Fatalf("new top item not visible: %v", tt.Texts())
	}

	// Default ClickAction == "paste": single-clicking a card immediately pastes & hides.
	if err := tt.Click("brand-new-top-item"); err != nil {
		t.Fatalf("single-click paste failed: %v", err)
	}
	tt.Frame()
	if pastedText != "brand-new-top-item" || pasteTriggered != 1 || hideCount != 1 {
		t.Fatalf("expected single-click paste+hide, got text=%q triggers=%d hides=%d", pastedText, pasteTriggered, hideCount)
	}
	if !a.IsSelfSequence(seq) {
		t.Fatalf("expected IsSelfSequence(%d) to be true", seq)
	}

	// KeepOpen lock: clicking pastes WITHOUT hiding the panel.
	a.ToggleKeepOpen()
	tt.Frame()
	if err := tt.Click("Files"); err != nil {
		t.Fatalf("click Files filter failed: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(pastedFiles) != 2 || pasteTriggered != 2 || hideCount != 1 {
		t.Fatalf("KeepOpen should paste without hiding: files=%v triggers=%d hides=%d", pastedFiles, pasteTriggered, hideCount)
	}
	a.ToggleKeepOpen()
	tt.Frame()

	// Space opens Detail drawer; JSON pretty-print & copy formatted JSON work without mutating raw entry.
	if err := tt.Click("All"); err != nil {
		t.Fatalf("click All filter failed: %v", err)
	}
	tt.Frame()
	a.FocusSearch()
	tt.Frame()
	tt.Type("instant-search")
	tt.Frame()
	if len(a.Items.Peek()) != 1 {
		t.Fatalf("expected 1 JSON match, got %d", len(a.Items.Peek()))
	}
	jsonID := a.Items.Peek()[0].ID
	rawBefore, _ := clipStore.Get(jsonID)

	a.OpenDetail(jsonID)
	tt.Frame()
	if err := tt.Click("Copy formatted JSON"); err != nil {
		t.Fatalf("click Copy formatted JSON failed: %v", err)
	}
	tt.Frame()
	if !strings.Contains(pastedText, "\n  \"service\"") {
		t.Fatalf("expected pretty-printed JSON copied, got %q", pastedText)
	}
	rawAfter, _ := clipStore.Get(jsonID)
	if rawAfter.Text != rawBefore.Text {
		t.Fatalf("CopyFormattedJSON must not mutate stored entry")
	}

	// Multiline TextArea edit works cleanly and Esc exits back to search focus.
	if err := tt.Click("Edit"); err != nil {
		t.Fatalf("click Edit failed: %v", err)
	}
	tt.Frame()
	a.EditDraft.Set("line one\nline two")
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if a.Editing.Peek() {
		t.Fatal("expected Ctrl+Enter to commit edit")
	}
	edited, _ := clipStore.Get(jsonID)
	if edited.Text != "line one\nline two" {
		t.Fatalf("expected edited text saved, got %q", edited.Text)
	}

	// Link HTML paste in detail view.
	a.CloseDetail()
	tt.Frame()
	if err := tt.Click("Clear search"); err != nil {
		t.Fatalf("click Clear search failed: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Link"); err != nil {
		t.Fatalf("click Link failed: %v", err)
	}
	tt.Frame()
	a.OpenDetail("")
	tt.Frame()
	if err := tt.Click("Paste formatted"); err != nil {
		t.Fatalf("click Paste formatted failed: %v", err)
	}
	tt.Frame()
	if !strings.Contains(pastedHTML, "<a href=") {
		t.Fatalf("expected HTML payload to be written, got %q", pastedHTML)
	}

	// Clicking Settings icon opens standalone Settings window hook.
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings failed: %v", err)
	}
	tt.Frame()
	if settingsOpened != 1 {
		t.Fatalf("expected standalone Settings window to open once, got %d", settingsOpened)
	}

	// Delete & Undo restore.
	a.CloseDetail()
	a.Query.Set("")
	a.Filter.Set(clip.FilterAll)
	a.RefreshItems()
	tt.Frame()
	beforeCount := clipStore.Count()
	targetID := a.SelectedID.Peek()
	a.DeleteEntry(targetID)
	tt.Frame()
	if clipStore.Count() != beforeCount-1 || !a.UndoAvailable.Peek() {
		t.Fatalf("expected delete + undo toast: count=%d undo=%v", clipStore.Count(), a.UndoAvailable.Peek())
	}
	if !a.UndoDelete() {
		t.Fatal("expected UndoDelete to succeed")
	}
	tt.Frame()
	if clipStore.Count() != beforeCount {
		t.Fatalf("expected restored count %d, got %d", beforeCount, clipStore.Count())
	}

	// Clear unpinned confirmation modal.
	a.RequestClearUnpinned()
	tt.Frame()
	if err := tt.Click("Clear unpinned items"); err != nil {
		t.Fatalf("confirm clear failed: %v", err)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	for _, item := range clipStore.All() {
		if !item.Pinned {
			t.Fatalf("expected only pinned items after ClearUnpinned, found %+v", item)
		}
	}

	// Strict MyGo 1.0 reactive hygiene checks.
	if v := tt.Untracked(); len(v) > 0 {
		t.Fatalf("untracked signal reads: %+v", v)
	}
	if v := tt.OwnedWrites(); len(v) > 0 {
		t.Fatalf("owned writes during view: %+v", v)
	}
	if v := tt.StaticEffects(); len(v) > 0 {
		t.Fatalf("static effects: %+v", v)
	}
}

func TestStandaloneSettingsWindowAndZeroRebuildOpacity(t *testing.T) {
	i18n.SetLanguage(i18n.English)
	dir := t.TempDir()
	clipStore := clip.NewStore(dir, 500)
	settingsStore := settings.NewStore(dir)
	cfg := settings.Default()

	a := New(clipStore, settingsStore, cfg)
	a.DataDir = dir
	a.InstalledList = func() []string { return []string{"Segoe UI", "Noto Serif Khitan Small Script", "Consolas"} }
	a.Updates = NewUpdateController(a, &fakeUpdateProvider{
		enabled: true,
		cand:    &kitupdater.Candidate{Version: "0.2.0", PageURL: ProjectURL},
	}, "0.1.0", "amd64", nil)
	a.ExportPinned = func() {}
	a.ImportPinned = func() {}
	a.OpenDataDir = func() {}
	a.OpenURL = func(string) {}
	a.SeedDemo()

	// CuratedFonts filters obscure ancient script Noto fonts while keeping clean UI/mono fonts.
	fonts := a.CuratedFonts()
	for _, f := range fonts {
		if strings.Contains(f, "Khitan") {
			t.Fatalf("expected obscure script font to be filtered out, got %v", fonts)
		}
	}

	tt := ui.NewTesterWith(a.SettingsView, 780, 580, ui.TesterOptions{Dark: true})
	defer tt.Close()
	tt.SetVibrancy(false)
	tt.Frame()

	// Switch to Appearance tab and verify smooth opacity update NEVER bumps ThemeRev!
	if err := tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance tab failed: %v", err)
	}
	tt.Frame()
	revBefore := a.ThemeRev.Peek()
	var appliedOp float64
	a.ApplyMaterial = func(_ string, op float64) { appliedOp = op }
	a.SetMaterialOpacity(0.86)
	tt.Frame()
	if a.ThemeRev.Peek() != revBefore {
		t.Fatalf("SetMaterialOpacity must NOT bump ThemeRev (causes slider teardown): before=%d after=%d", revBefore, a.ThemeRev.Peek())
	}
	if appliedOp != 0.86 || a.MaterialOpacitySig.Peek() != 0.86 {
		t.Fatalf("expected opacity 0.86 applied live, got hook=%v sig=%v", appliedOp, a.MaterialOpacitySig.Peek())
	}

	// Switch to Privacy tab, apply IgnoredApps, and verify SettingsToast displays inside Settings window.
	if err := tt.Click("History & privacy"); err != nil {
		t.Fatalf("click History & privacy tab failed: %v", err)
	}
	tt.Frame()
	a.IgnoredDraft.Set("1Password.exe\nKeePassXC.exe\nCustomVault.exe")
	if err := tt.Click("Apply list"); err != nil {
		t.Fatalf("click Apply list failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ignored apps updated") {
		t.Fatalf("expected SettingsToast visible inside Settings window, texts=%v", tt.Texts())
	}

	// Switch to Updates tab.
	if err := tt.Click("About & updates"); err != nil {
		t.Fatalf("click About & updates tab failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("About & local data") {
		t.Fatalf("expected About & local data section in Updates tab")
	}

	// Cross-page search: find a setting on another page and jump there.
	a.SettingsQuery.Set("自动粘贴")
	tt.Frame()
	if !tt.HasText("Search Results") || !tt.HasText("Auto-paste") {
		t.Fatalf("settings search results missing, texts=%v", tt.Texts())
	}
	if err := tt.Click("Auto-paste"); err != nil {
		t.Fatalf("click search result: %v", err)
	}
	tt.Frame()
	if a.SettingsTab.Peek() != "input" || a.SettingsQuery.Peek() != "" {
		t.Fatalf("search result did not jump to input: tab=%q query=%q", a.SettingsTab.Peek(), a.SettingsQuery.Peek())
	}

	if v := tt.Untracked(); len(v) > 0 {
		t.Fatalf("settings untracked reads: %+v", v)
	}
	if v := tt.OwnedWrites(); len(v) > 0 {
		t.Fatalf("settings owned writes: %+v", v)
	}
	if v := tt.StaticEffects(); len(v) > 0 {
		t.Fatalf("settings static effects: %+v", v)
	}
}

func TestPrivacyBlocklistSecretsPauseAndSelfEcho(t *testing.T) {
	clipStore := clip.NewStore("", 100)
	a := New(clipStore, nil, settings.Default())

	if a.RecordText("my-secret-password", "1Password.exe") {
		t.Fatal("expected 1Password.exe copy to be ignored")
	}
	if a.RecordText("sk-proj-abcdefghijklmnopqrstuvwxyz123456", "Code.exe") {
		t.Fatal("expected API key to be ignored")
	}
	if !a.RecordText("hello lite-clip", "Code.exe") {
		t.Fatal("expected normal text to be recorded")
	}
	if !a.RecordFiles([]string{`D:\test.txt`}, "explorer.exe") {
		t.Fatal("expected file list to be recorded")
	}
	a.MarkSelfWrite(clip.HashText("echo-test"))
	if a.RecordText("echo-test", "LiteClip.exe") {
		t.Fatal("expected suppressed self-write echo to be skipped")
	}
	a.TogglePause()
	if a.RecordText("while-paused", "Code.exe") {
		t.Fatal("expected copy while paused to be skipped")
	}
	if clipStore.Count() != 2 {
		t.Fatalf("expected 2 recorded items, got %d", clipStore.Count())
	}
}

func TestWindowsICOAndPausedTrayIcon(t *testing.T) {
	ico := RenderWindowsICO()
	if len(ico) < 100 || ico[0] != 0 || ico[1] != 0 || ico[2] != 1 || ico[3] != 0 || ico[4] != 6 {
		t.Fatalf("invalid ICO header: len=%d head=%x", len(ico), ico[:min(8, len(ico))])
	}
	if len(TrayIcon()) == 0 || len(TrayIconPaused()) == 0 || len(WindowIcon()) == 0 {
		t.Fatal("expected non-empty window, tray, and paused tray PNGs")
	}
}

func TestExportPreviews(t *testing.T) {
	outDir := os.Getenv("LITE_CLIP_PREVIEW_DIR")
	if outDir == "" {
		t.Skip("set LITE_CLIP_PREVIEW_DIR to export headless previews")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	i18n.SetLanguage(i18n.Chinese)

	render := func(name string, viewFn func(*App) func(), w, h float32, dark bool, setupFn func(*App)) {
		clipStore := clip.NewStore("", 500)
		cfg := settings.Default()
		if dark {
			cfg.Theme = "dark"
		} else {
			cfg.Theme = "light"
		}
		a := New(clipStore, nil, cfg)
		a.DataDir = `C:\Users\User\AppData\Roaming\Lite Clip`
		a.InstalledList = func() []string { return []string{"Segoe UI", "Microsoft YaHei UI", "Consolas"} }
		a.Updates = NewUpdateController(a, &fakeUpdateProvider{enabled: false}, "0.1.0", "amd64", nil)
		a.ExportPinned = func() {}
		a.ImportPinned = func() {}
		a.OpenDataDir = func() {}
		a.RevealFile = func(string) {}
		a.OpenURL = func(string) {}
		a.SaveImage = func(clip.Entry) {}
		a.SeedDemo()
		if setupFn != nil {
			setupFn(a)
		}
		tt := ui.NewTesterWith(viewFn(a), w, h, ui.TesterOptions{Dark: dark})
		defer tt.Close()
		tt.SetVibrancy(false)
		tt.Frame()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	mainView := func(a *App) func() { return a.View }
	settingsView := func(a *App) func() { return a.SettingsView }

	render("main_dark.png", mainView, 420, 580, true, nil)
	render("main_light.png", mainView, 420, 580, false, nil)
	render("main_detail_json.png", mainView, 420, 580, true, func(a *App) {
		a.Query.Set("instant-search")
		a.RefreshItems()
		a.OpenDetail("")
	})
	render("main_detail_edit.png", mainView, 420, 580, true, func(a *App) {
		a.Query.Set("deployments")
		a.RefreshItems()
		if e, ok := a.SelectedEntryPeek(); ok {
			a.BeginEdit(e)
		}
	})
	render("settings_general_dark.png", settingsView, 780, 580, true, func(a *App) {
		a.SettingsTab.Set("general")
	})
	render("settings_appearance_dark.png", settingsView, 780, 580, true, func(a *App) {
		a.SettingsTab.Set("appearance")
	})
	render("settings_appearance_light.png", settingsView, 780, 580, false, func(a *App) {
		a.SettingsTab.Set("appearance")
	})
	render("settings_privacy_dark.png", settingsView, 780, 580, true, func(a *App) {
		a.SettingsTab.Set("privacy")
	})
	render("settings_updates_dark.png", settingsView, 780, 580, true, func(a *App) {
		a.SettingsTab.Set("updates")
	})
}
