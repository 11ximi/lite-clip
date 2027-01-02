// Package app implements Lite Clip's retained-mode MyGo 1.0 UI and state
// orchestration across the compact floating clipboard panel and the dedicated
// native Settings window.
package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/11ximi/lite-ui/tokens"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

// Version is the fallback development version when MyGo production metadata is absent.
const Version = "0.1.10"

// ProjectURL is the GitHub repository URL shown in Settings > Updates & About.
const ProjectURL = "https://github.com/11ximi/lite-clip"

// ActivateMode controls how a selected entry is written back to the clipboard.
type ActivateMode uint8

const (
	// ActivatePlain writes plain text (or image / file list) and optionally auto-pastes.
	ActivatePlain ActivateMode = iota
	// ActivateFormatted writes rich HTML when available (otherwise plain text).
	ActivateFormatted
	// ActivatePathsAsText writes a file entry's paths joined by newlines as plain text.
	ActivatePathsAsText
	// ActivateSingleLine collapses whitespace/newlines before pasting.
	ActivateSingleLine
)

type deletedRecord struct {
	entry    clip.Entry
	imgBytes []byte
	index    int
}

// App holds Lite Clip's signals, stores, and platform hooks.
type App struct {
	Store         *clip.Store
	SettingsStore *settings.Store
	Settings      settings.Settings
	Updates       *UpdateController
	Demo          bool
	SystemLocale  string
	DataDir       string

	// Reactive UI signals (written only on the UI thread).
	Query                *ui.Signal[string]
	Filter               *ui.Signal[clip.FilterKind]
	SelectedID           *ui.Signal[string]
	Items                *ui.Signal[[]clip.Entry]
	TotalCount           *ui.Signal[int]
	Stats                *ui.Signal[clip.StoreStats]
	Paused               *ui.Signal[bool]
	KeepOpen             *ui.Signal[bool]
	DetailOpen           *ui.Signal[bool]
	FormatJSONPreview    *ui.Signal[bool]
	Editing              *ui.Signal[bool]
	EditDraft            *ui.Signal[string]
	ConfirmClearOpen     *ui.Signal[bool]
	SettingsConfirmClear *ui.Signal[bool]
	SettingsTab          *ui.Signal[string]
	SettingsQuery        *ui.Signal[string]
	SettingsFocus        *ui.Signal[string]

	// Main panel toast + undo state.
	Toast         *ui.Signal[string]
	ToastErr      *ui.Signal[bool]
	UndoAvailable *ui.Signal[bool]

	// Dedicated top-layer toast inside the standalone Settings window.
	SettingsToast    *ui.Signal[string]
	SettingsToastErr *ui.Signal[bool]

	HotkeyError        *ui.Signal[string]
	AutoPasteSig       *ui.Signal[bool]
	ClickActionSig     *ui.Signal[string]
	MaterialModeSig    *ui.Signal[string]
	MaterialOpacitySig *ui.Signal[float64]

	// ThemeRev triggers root visual rebuilds ONLY for theme/accent/font/language changes.
	// Material mode & opacity NEVER bump ThemeRev so dragging the opacity slider stays 60fps.
	ThemeRev *ui.Signal[uint64]
	// SettingsRev syncs settings controls without rebuilding any window tree or jumping scroll.
	SettingsRev *ui.Signal[uint64]
	// ClockTick refreshes relative timestamps on show and periodically while visible.
	ClockTick    *ui.Signal[uint64]
	AliasDraft   *ui.Signal[string]
	IgnoredDraft *ui.Signal[string]

	searchInput ui.Element
	aliasInput  ui.Element
	listScroll  *ui.ScrollState
	cardElems   map[string]ui.Element

	// Platform & lifecycle hooks (wired in main.go, injectable in tests).
	SystemDark         func() bool
	WindowCornerRadius func() float32
	Dispatch           func(func())
	GetClipSeq         func() uint32
	WriteText          func(string)
	WriteHTML          func(text, html string)
	WriteImage         func([]byte) error
	WriteFiles         func([]string) error
	OpenURL            func(string)
	OpenDataDir        func()
	RevealFile         func(string)
	SaveImage          func(clip.Entry)
	ExportPinned       func()
	ImportPinned       func()
	HidePanel          func()
	ShowPanel          func()
	ShowSettingsWindow func()
	HideSettingsWindow func()
	AfterPaste         func()
	Notify             func(title, body string)
	ApplyHotkey        func(string) error
	ApplyTheme         func(string)
	ApplyMaterial      func(string, float64)
	ApplyStartup       func(enabled, silent bool) error
	InstalledList      func() []string
	OnTraySync         func()
	Quit               func()
	Now                func() time.Time

	mu               sync.Mutex
	suppressSeq      uint32
	suppressHash     string
	suppressUntil    time.Time
	toastTimer       *time.Timer
	settingsToastTmr *time.Timer
	opacitySaveTimer *time.Timer
	undoTimer        *time.Timer
	lastDeleted      *deletedRecord
	imgCache         map[string]*ui.Bitmap
	thumbCache       map[string]*ui.Bitmap
	demoImages       map[string][]byte
	lastPrune        time.Time
}

// New constructs an App backed by clipStore and settingsStore.
func New(clipStore *clip.Store, settingsStore *settings.Store, cfg settings.Settings) *App {
	RegisterIcons()
	cfg = cfg.Normalize()
	if clipStore != nil {
		_ = clipStore.SetRetentionDays(cfg.RetentionDays)
	}
	a := &App{
		Store:                clipStore,
		SettingsStore:        settingsStore,
		Settings:             cfg,
		Query:                ui.NewSignal(""),
		Filter:               ui.NewSignal(clip.FilterAll),
		SelectedID:           ui.NewSignal(""),
		Items:                ui.NewSignalFunc([]clip.Entry(nil), nil),
		TotalCount:           ui.NewSignal(0),
		Stats:                ui.NewSignal(clip.StoreStats{}),
		Paused:               ui.NewSignal(false),
		KeepOpen:             ui.NewSignal(false),
		DetailOpen:           ui.NewSignal(false),
		FormatJSONPreview:    ui.NewSignal(true),
		Editing:              ui.NewSignal(false),
		EditDraft:            ui.NewSignal(""),
		ConfirmClearOpen:     ui.NewSignal(false),
		SettingsConfirmClear: ui.NewSignal(false),
		SettingsTab:          ui.NewSignal("input"),
		SettingsQuery:        ui.NewSignal(""),
		SettingsFocus:        ui.NewSignal(""),
		Toast:                ui.NewSignal(""),
		ToastErr:             ui.NewSignal(false),
		UndoAvailable:        ui.NewSignal(false),
		SettingsToast:        ui.NewSignal(""),
		SettingsToastErr:     ui.NewSignal(false),
		HotkeyError:          ui.NewSignal(""),
		AutoPasteSig:         ui.NewSignal(cfg.AutoPaste),
		ClickActionSig:       ui.NewSignal(cfg.ClickAction),
		MaterialModeSig:      ui.NewSignal(cfg.WindowMaterial),
		MaterialOpacitySig:   ui.NewSignal(cfg.MaterialOpacity),
		ThemeRev:             ui.NewSignal(uint64(0)),
		SettingsRev:          ui.NewSignal(uint64(0)),
		ClockTick:            ui.NewSignal(uint64(0)),
		AliasDraft:           ui.NewSignal(""),
		IgnoredDraft:         ui.NewSignal(strings.Join(cfg.IgnoredApps, "\n")),
		listScroll:           ui.NewScrollState(),
		cardElems:            make(map[string]ui.Element),
		Now:                  time.Now,
		imgCache:             make(map[string]*ui.Bitmap),
		thumbCache:           make(map[string]*ui.Bitmap),
		demoImages:           make(map[string][]byte),
	}
	a.RefreshItems()
	return a
}

// windowRadius matches the panel's rounded corners to the actual window corner
// radius on screen (8 DIPs on Windows 11, configured radius on macOS, 0 on
// square-cornered platforms), falling back to WorkspaceRadius so the panel
// never leaves a transparent gap or double outline at its corners.
func (a *App) windowRadius() float32 {
	if a.WindowCornerRadius != nil {
		if r := a.WindowCornerRadius(); r > 0 {
			return r
		}
	}
	return tokens.WorkspaceRadius
}

// Tokens computes the active Arc semantic design tokens.
func (a *App) Tokens(sysDark bool) tokens.Tokens {
	return tokens.ForMode(a.Settings.Theme, sysDark, a.Settings.AccentColor)
}

// UIFontStack returns the resolved interface font stack with fallback.
func (a *App) UIFontStack() string {
	return kittheme.AlwaysFallbackUIFontStack(a.Settings.FontFamily)
}

// CuratedFonts returns installed fonts with clean UI/CJK/monospace choices
// prioritized first and obscure Unicode script-only fonts filtered out.
func (a *App) CuratedFonts() []string {
	var raw []string
	if a.InstalledList != nil {
		raw = a.InstalledList()
	} else {
		for _, f := range ui.FontFamilies() {
			raw = append(raw, f.Name)
		}
	}
	all := kittheme.NormalizeFontChoices(a.Settings.FontFamily, raw)
	preferredOrder := []string{
		"Segoe UI", "Segoe UI Variable", "Microsoft YaHei UI", "Microsoft YaHei",
		"PingFang SC", "SF Pro Display", "SF Pro Text", "Inter",
		"Source Han Sans SC", "Noto Sans CJK SC", "Noto Sans SC", "Noto Sans",
		"Cascadia Code", "Cascadia Mono", "Consolas", "JetBrains Mono", "Fira Code",
		"DejaVu Sans", "DejaVu Sans Mono", "Ubuntu", "Roboto", "Arial",
	}
	priority := make(map[string]int, len(preferredOrder))
	for i, name := range preferredOrder {
		priority[strings.ToLower(name)] = i + 1
	}

	var top, rest []string
	cur := strings.ToLower(strings.TrimSpace(a.Settings.FontFamily))
	for _, name := range all {
		low := strings.ToLower(name)
		if priority[low] > 0 || (cur != "" && low == cur) {
			top = append(top, name)
			continue
		}
		if isObscureScriptFont(low) {
			continue
		}
		rest = append(rest, name)
	}
	slices.SortStableFunc(top, func(x, y string) int {
		px := priority[strings.ToLower(x)]
		py := priority[strings.ToLower(y)]
		if px == 0 {
			px = 999
		}
		if py == 0 {
			py = 999
		}
		return px - py
	})
	return append(top, rest...)
}

func isObscureScriptFont(low string) bool {
	// Keep standard Latin/CJK/Mono Noto families; filter ancient/rare script packs.
	if strings.HasPrefix(low, "noto ") {
		keep := []string{
			"noto sans", "noto serif", "noto mono", "noto color emoji",
			"noto sans cjk", "noto serif cjk", "noto sans sc", "noto sans tc",
			"noto sans mono", "noto sans display",
		}
		for _, k := range keep {
			if low == k || strings.HasPrefix(low, k+" ") {
				// Still filter e.g. "noto sans adlam", "noto serif khitan"
				rest := strings.TrimSpace(strings.TrimPrefix(low, k))
				if rest == "" || strings.HasPrefix(rest, "cjk") || strings.HasPrefix(rest, "sc") ||
					strings.HasPrefix(rest, "tc") || strings.HasPrefix(rest, "jp") ||
					strings.HasPrefix(rest, "kr") || strings.HasPrefix(rest, "mono") ||
					strings.HasPrefix(rest, "display") || strings.HasPrefix(rest, "ui") {
					return false
				}
			}
		}
		return true
	}
	return false
}

// BumpTheme refreshes visual theme/accent/font/language consumers.
func (a *App) BumpTheme() {
	a.ThemeRev.Update(func(v uint64) uint64 { return v + 1 })
	a.SettingsRev.Update(func(v uint64) uint64 { return v + 1 })
}

// BumpSettings notifies settings controls without rebuilding any window tree.
func (a *App) BumpSettings() {
	a.SettingsRev.Update(func(v uint64) uint64 { return v + 1 })
}

// TickClock refreshes relative timestamps ("just now" -> "1 minute ago") across
// both the card list and the detail view so they never disagree.
func (a *App) TickClock() {
	a.ClockTick.Update(func(v uint64) uint64 { return v + 1 })
}

// PrepareSettings syncs editable draft fields from persisted Settings before
// showing the standalone Settings window.
func (a *App) PrepareSettings() {
	a.SettingsConfirmClear.Set(false)
	a.IgnoredDraft.Set(strings.Join(a.Settings.IgnoredApps, "\n"))
	a.MaterialModeSig.Set(a.Settings.WindowMaterial)
	a.MaterialOpacitySig.Set(a.Settings.MaterialOpacity)
	a.BumpSettings()
}

// OpenSettings opens and focuses the standalone native Settings window.
func (a *App) OpenSettings() {
	a.PrepareSettings()
	if a.ShowSettingsWindow != nil {
		a.ShowSettingsWindow()
	}
}

// CloseSettings flushes any modified IgnoredApps draft and hides the Settings window.
func (a *App) CloseSettings() {
	a.FlushSettingsDrafts()
	a.SettingsConfirmClear.Set(false)
	if a.HideSettingsWindow != nil {
		a.HideSettingsWindow()
	}
}

// FlushSettingsDrafts persists any pending debounced opacity or IgnoredApps edits.
func (a *App) FlushSettingsDrafts() {
	a.mu.Lock()
	if a.opacitySaveTimer != nil {
		a.opacitySaveTimer.Stop()
		a.opacitySaveTimer = nil
	}
	a.mu.Unlock()

	changed := false
	parsed := settings.ParseIgnoredAppsText(a.IgnoredDraft.Peek())
	if !slices.Equal(parsed, a.Settings.IgnoredApps) {
		a.Settings.IgnoredApps = parsed
		a.IgnoredDraft.Set(strings.Join(parsed, "\n"))
		changed = true
	}
	if op := tokens.ClampMaterialOpacity(a.MaterialOpacitySig.Peek()); op != a.Settings.MaterialOpacity {
		a.Settings.MaterialOpacity = op
		changed = true
	}
	if changed {
		a.SaveSettingsOnly()
	}
}

// SetWindowMaterial updates window material live without rebuilding the UI tree.
func (a *App) SetWindowMaterial(mode string) {
	norm := tokens.NormalizeMaterial(mode)
	a.Settings.WindowMaterial = norm
	a.MaterialModeSig.Set(norm)
	if a.ApplyMaterial != nil {
		a.ApplyMaterial(norm, a.Settings.MaterialOpacity)
	}
	a.SaveSettingsOnly()
}

// SetMaterialOpacity updates glass opacity smoothly during slider drag without
// triggering ThemeRev or tearing down the Settings tree.
func (a *App) SetMaterialOpacity(v float64) {
	clamped := tokens.ClampMaterialOpacity(v)
	a.Settings.MaterialOpacity = clamped
	if a.MaterialOpacitySig.Peek() != clamped {
		a.MaterialOpacitySig.Set(clamped)
	}
	if a.ApplyMaterial != nil {
		a.ApplyMaterial(a.Settings.WindowMaterial, clamped)
	}
	a.scheduleOpacitySave()
}

func (a *App) scheduleOpacitySave() {
	a.mu.Lock()
	if a.opacitySaveTimer != nil {
		a.opacitySaveTimer.Stop()
	}
	if a.Dispatch != nil {
		a.opacitySaveTimer = time.AfterFunc(180*time.Millisecond, func() {
			a.Dispatch(func() {
				if a.SettingsStore != nil {
					_ = a.SettingsStore.Save(a.Settings)
				}
			})
		})
	} else if a.SettingsStore != nil {
		_ = a.SettingsStore.Save(a.Settings)
	}
	a.mu.Unlock()
}

// ToggleKeepOpen toggles the top-bar window pin lock so users can paste multiple
// items consecutively without the panel hiding.
func (a *App) ToggleKeepOpen() {
	a.KeepOpen.Set(!a.KeepOpen.Peek())
}

// FocusSearch moves keyboard focus to the search input when mounted.
func (a *App) FocusSearch() {
	if a.searchInput.Valid() {
		a.searchInput.Focus()
	}
}

// OpenDetail opens the full-width Preview / Edit drawer for entry id (or current selection).
func (a *App) OpenDetail(id string) {
	if id != "" {
		a.SelectID(id)
	}
	if a.SelectedID.Peek() == "" {
		return
	}
	a.Editing.Set(false)
	a.DetailOpen.Set(true)
}

// CloseDetail exits the Preview / Edit drawer and restores focus to search.
func (a *App) CloseDetail() {
	a.Editing.Set(false)
	a.DetailOpen.Set(false)
	a.FocusSearch()
}

// PrepareForShow resets transient detail/search/selection state, refreshes
// relative timestamps, runs throttled TTL expiry pruning, and focuses the search
// bar right before showing. Selection always starts at the newest entry.
func (a *App) PrepareForShow() {
	a.DetailOpen.Set(false)
	a.Editing.Set(false)
	a.ConfirmClearOpen.Set(false)
	if a.Query.Peek() != "" {
		a.Query.Set("")
	}
	if a.Filter.Peek() != clip.FilterAll {
		a.Filter.Set(clip.FilterAll)
	}
	// 每次唤出都从最新一条开始，不沿用上次选中（列表稍后会滚回顶部）。
	if a.SelectedID.Peek() != "" {
		a.SelectedID.Set("")
	}
	now := a.Now()
	a.mu.Lock()
	duePrune := a.lastPrune.IsZero() || now.Sub(a.lastPrune) >= 10*time.Minute
	if duePrune {
		a.lastPrune = now
	}
	a.mu.Unlock()
	if duePrune && a.Store != nil {
		if n, _ := a.Store.PruneExpired(); n > 0 && a.OnTraySync != nil {
			a.OnTraySync()
		}
	}
	a.TickClock()
	a.RefreshItems()
	if a.listScroll != nil {
		a.listScroll.ScrollTo(0, 0)
	}
	a.FocusSearch()
}

// RefreshItems recomputes the filtered list, storage stats, and maintains a valid selection.
func (a *App) RefreshItems() {
	if a.Store == nil {
		return
	}
	filtered := a.Store.Filter(a.Query.Peek(), a.Filter.Peek())
	a.Items.Set(filtered)
	st := a.Store.Stats()
	a.TotalCount.Set(st.Total)
	a.Stats.Set(st)

	curID := a.SelectedID.Peek()
	found := false
	for _, e := range filtered {
		if e.ID == curID {
			found = true
			a.AliasDraft.Set(e.Alias)
			break
		}
	}
	if !found {
		a.Editing.Set(false)
		if len(filtered) > 0 {
			a.SelectedID.Set(filtered[0].ID)
			a.AliasDraft.Set(filtered[0].Alias)
		} else {
			a.SelectedID.Set("")
			a.AliasDraft.Set("")
			a.DetailOpen.Set(false)
		}
	}
}

// SelectedEntry returns the currently selected entry from the visible list,
// tracking both SelectedID and Items signals.
func (a *App) SelectedEntry() (clip.Entry, bool) {
	return findSelectedEntry(a.SelectedID.Get(), a.Items.Get())
}

// SelectedEntryPeek returns the currently selected entry without tracking signals
// (safe inside DynamicOn builder callbacks whose key function already tracked them).
func (a *App) SelectedEntryPeek() (clip.Entry, bool) {
	return findSelectedEntry(a.SelectedID.Peek(), a.Items.Peek())
}

func findSelectedEntry(id string, items []clip.Entry) (clip.Entry, bool) {
	for _, e := range items {
		if e.ID == id {
			return e, true
		}
	}
	if len(items) > 0 {
		return items[0], true
	}
	return clip.Entry{}, false
}

// SelectID sets the selected entry and syncs the alias input draft.
func (a *App) SelectID(id string) {
	if a.SelectedID.Peek() != id {
		a.Editing.Set(false)
	}
	a.SelectedID.Set(id)
	for _, e := range a.Items.Peek() {
		if e.ID == id {
			a.AliasDraft.Set(e.Alias)
			return
		}
	}
	a.AliasDraft.Set("")
}

// MoveSelection shifts selection by delta (-1 up, +1 down), clamping cleanly at
// the top/bottom boundaries and scrolling the exact card element into view.
func (a *App) MoveSelection(delta int) {
	items := a.Items.Peek()
	if len(items) == 0 {
		return
	}
	cur := a.SelectedID.Peek()
	idx := 0
	for i, e := range items {
		if e.ID == cur {
			idx = i
			break
		}
	}
	next := idx + delta
	if next < 0 {
		next = 0
	} else if next >= len(items) {
		next = len(items) - 1
	}
	id := items[next].ID
	a.SelectID(id)
	a.scrollCardIntoView(id)
}

// SelectEdge jumps to the first (end=false) or last (end=true) visible entry
// and scrolls the list cleanly to that card.
func (a *App) SelectEdge(end bool) {
	items := a.Items.Peek()
	if len(items) == 0 {
		return
	}
	target := items[0].ID
	if end {
		target = items[len(items)-1].ID
	}
	a.SelectID(target)
	a.scrollCardIntoView(target)
}

func (a *App) scrollCardIntoView(id string) {
	if el, ok := a.cardElems[id]; ok && el.Valid() {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
}

// CycleFilter advances the active category chip forward (or backward with reverse).
func (a *App) CycleFilter(reverse bool) {
	order := []clip.FilterKind{
		clip.FilterAll,
		clip.FilterPinned,
		clip.FilterText,
		clip.FilterImage,
		clip.FilterLink,
		clip.FilterFiles,
	}
	idx := slices.Index(order, a.Filter.Peek())
	if idx < 0 {
		idx = 0
	}
	if reverse {
		idx = (idx - 1 + len(order)) % len(order)
	} else {
		idx = (idx + 1) % len(order)
	}
	a.Filter.Set(order[idx])
	a.RefreshItems()
	if a.listScroll != nil {
		a.listScroll.ScrollTo(0, 0)
	}
	a.FocusSearch()
}

// ShowToast displays a transient feedback banner in the main panel.
func (a *App) ShowToast(msg string, isErr bool) {
	a.showToastInternal(msg, isErr, false)
}

func (a *App) showToastInternal(msg string, isErr, withUndo bool) {
	a.Toast.Set(msg)
	a.ToastErr.Set(isErr)
	a.UndoAvailable.Set(withUndo)
	a.mu.Lock()
	if a.toastTimer != nil {
		a.toastTimer.Stop()
	}
	if msg != "" && a.Dispatch != nil {
		dur := 3500 * time.Millisecond
		if withUndo {
			dur = 7 * time.Second
		}
		a.toastTimer = time.AfterFunc(dur, func() {
			a.Dispatch(func() {
				if a.Toast.Peek() == msg {
					a.Toast.Set("")
					a.UndoAvailable.Set(false)
				}
			})
		})
	}
	a.mu.Unlock()
}

// ShowSettingsToast displays a top-layer feedback banner directly inside the
// standalone Settings window so it is never hidden behind a modal.
func (a *App) ShowSettingsToast(msg string, isErr bool) {
	a.SettingsToast.Set(msg)
	a.SettingsToastErr.Set(isErr)
	a.mu.Lock()
	if a.settingsToastTmr != nil {
		a.settingsToastTmr.Stop()
	}
	if msg != "" && a.Dispatch != nil {
		a.settingsToastTmr = time.AfterFunc(3500*time.Millisecond, func() {
			a.Dispatch(func() {
				if a.SettingsToast.Peek() == msg {
					a.SettingsToast.Set("")
				}
			})
		})
	}
	a.mu.Unlock()
}

// MarkSelfWrite suppresses clipboard echo using both the OS clipboard sequence
// number (exact match for images/HTML/files/text) and content hash fallback.
func (a *App) MarkSelfWrite(hash string) {
	var seq uint32
	if a.GetClipSeq != nil {
		seq = a.GetClipSeq()
	}
	a.mu.Lock()
	a.suppressSeq = seq
	a.suppressHash = hash
	a.suppressUntil = a.Now().Add(2 * time.Second)
	a.mu.Unlock()
}

// RecordSelfSequence captures the OS clipboard sequence number immediately
// AFTER writing to the clipboard so the resulting OnChanged callback is ignored.
func (a *App) RecordSelfSequence() {
	if a.GetClipSeq == nil {
		return
	}
	seq := a.GetClipSeq()
	if seq == 0 {
		return
	}
	a.mu.Lock()
	a.suppressSeq = seq
	a.suppressUntil = a.Now().Add(3 * time.Second)
	a.mu.Unlock()
}

// IsSelfSequence reports whether seq matches the sequence number written by Lite Clip.
func (a *App) IsSelfSequence(seq uint32) bool {
	if seq == 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.suppressSeq != 0 && a.suppressSeq == seq
}

func (a *App) isSuppressed(hash string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.suppressHash != "" && a.suppressHash == hash && a.Now().Before(a.suppressUntil) {
		return true
	}
	return false
}

// RecordText ingests a plain text clipboard event.
func (a *App) RecordText(text, sourceProc string) bool {
	return a.RecordTextWithHTML(text, "", sourceProc)
}

// RecordTextWithHTML ingests a text+optional-HTML clipboard event after
// enforcing pause, process blocklist, secret filter, and self-write suppression.
func (a *App) RecordTextWithHTML(text, html, sourceProc string) bool {
	if a.Paused.Peek() || strings.TrimSpace(text) == "" {
		return false
	}
	if a.Settings.IsAppIgnored(sourceProc) {
		return false
	}
	if a.Settings.IgnoreSecrets && clip.LooksLikeSecret(text) {
		return false
	}
	if a.isSuppressed(clip.HashText(text)) {
		return false
	}
	if a.Settings.IgnoreSelectionNoise && clip.IsBorderNoise(text) {
		a.RestorePreviousClipboard()
		return false
	}
	if _, added, err := a.Store.AddTextWithHTML(text, html, sourceProc); err != nil || !added {
		return false
	}
	a.RefreshItems()
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
	return true
}

// RestorePreviousClipboard writes the newest history item back to the OS
// clipboard after a likely accidental border/separator selection overwrote it.
func (a *App) RestorePreviousClipboard() bool {
	if a.Store == nil {
		return false
	}
	items := a.Store.All()
	if len(items) == 0 {
		return false
	}
	e := items[0]
	if e.Kind == clip.KindText && clip.IsBorderNoise(e.Text) {
		return false
	}
	switch e.Kind {
	case clip.KindImage:
		raw, err := a.ReadEntryImage(e)
		if err != nil || len(raw) == 0 || a.WriteImage == nil {
			return false
		}
		a.MarkSelfWrite(e.Hash)
		if err := a.WriteImage(raw); err != nil {
			return false
		}
	case clip.KindFiles:
		if len(e.Files) == 0 || a.WriteFiles == nil {
			return false
		}
		a.MarkSelfWrite(e.Hash)
		if err := a.WriteFiles(e.Files); err != nil {
			return false
		}
	default:
		a.MarkSelfWrite(e.Hash)
		switch {
		case e.HTML != "" && a.WriteHTML != nil:
			a.WriteHTML(e.Text, e.HTML)
		case a.WriteText != nil:
			a.WriteText(e.Text)
		default:
			return false
		}
	}
	a.RecordSelfSequence()
	return true
}

// RecordFiles ingests a file-list clipboard event (e.g. from Windows Explorer).
func (a *App) RecordFiles(paths []string, sourceProc string) bool {
	if a.Paused.Peek() || len(paths) == 0 {
		return false
	}
	if a.Settings.IsAppIgnored(sourceProc) {
		return false
	}
	if a.isSuppressed(clip.HashFiles(paths)) {
		return false
	}
	if _, added, err := a.Store.AddFiles(paths, sourceProc); err != nil || !added {
		return false
	}
	a.RefreshItems()
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
	return true
}

// RecordImage ingests a clipboard image event after enforcing pause, process
// blocklist, and self-write suppression.
func (a *App) RecordImage(pngBytes []byte, sourceProc string) bool {
	if a.Paused.Peek() || len(pngBytes) == 0 {
		return false
	}
	if a.Settings.IsAppIgnored(sourceProc) {
		return false
	}
	if a.isSuppressed(clip.HashBytes(pngBytes)) {
		return false
	}
	if _, added, err := a.Store.AddImage(pngBytes, sourceProc); err != nil || !added {
		return false
	}
	a.RefreshItems()
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
	return true
}

// ActivateEntry writes entry to the OS clipboard using ActivatePlain mode.
// When dismiss is true, hides the panel (unless KeepOpen is locked) and triggers auto-paste.
func (a *App) ActivateEntry(e clip.Entry, dismiss bool) {
	a.ActivateEntryWith(e, ActivatePlain, dismiss)
}

// ActivateEntryWith writes entry to the OS clipboard according to mode,
// promotes it in history, and optionally hides the panel and triggers auto-paste.
func (a *App) ActivateEntryWith(e clip.Entry, mode ActivateMode, dismiss bool) {
	if e.ID == "" {
		return
	}
	if fresh, ok := a.Store.Get(e.ID); ok {
		e = fresh
	}
	switch e.Kind {
	case clip.KindImage:
		raw, err := a.ReadEntryImage(e)
		if err != nil || len(raw) == 0 {
			a.ShowToast(i18n.Tf("Couldn't read image: %s", err), true)
			return
		}
		a.MarkSelfWrite(clip.HashBytes(raw))
		if a.WriteImage != nil {
			_ = a.WriteImage(raw)
		}
		a.RecordSelfSequence()
	case clip.KindFiles:
		if mode == ActivatePathsAsText || a.WriteFiles == nil {
			text := e.FilesAsText()
			a.MarkSelfWrite(clip.HashText(text))
			if a.WriteText != nil {
				a.WriteText(text)
			}
			a.RecordSelfSequence()
		} else {
			a.MarkSelfWrite(clip.HashFiles(e.Files))
			_ = a.WriteFiles(e.Files)
			a.RecordSelfSequence()
		}
	default:
		outText := e.Text
		if mode == ActivateSingleLine {
			outText = clip.SingleLine(outText)
		}
		a.MarkSelfWrite(clip.HashText(outText))
		if mode == ActivateFormatted && e.HTML != "" && a.WriteHTML != nil {
			a.WriteHTML(outText, e.HTML)
		} else if a.WriteText != nil {
			a.WriteText(outText)
		}
		a.RecordSelfSequence()
	}

	_ = a.Store.Touch(e.ID)
	a.RefreshItems()

	if dismiss {
		if !a.KeepOpen.Peek() && a.HidePanel != nil {
			a.HidePanel()
		}
		if a.Settings.AutoPaste && a.AfterPaste != nil {
			a.AfterPaste()
			if a.KeepOpen.Peek() {
				a.ShowToast(i18n.T("Pasted"), false)
			}
		} else if a.KeepOpen.Peek() {
			a.ShowToast(i18n.T("Copied to clipboard"), false)
		}
		return
	}
	a.ShowToast(i18n.T("Copied to clipboard"), false)
}

// CopyRawText writes an arbitrary string directly to the OS clipboard without modifying history.
func (a *App) CopyRawText(text, toastMsg string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	a.MarkSelfWrite(clip.HashText(text))
	if a.WriteText != nil {
		a.WriteText(text)
	}
	a.RecordSelfSequence()
	if toastMsg == "" {
		toastMsg = i18n.T("Copied to clipboard")
	}
	a.ShowToast(toastMsg, false)
}

// CopyFormattedJSON pretty-prints a valid JSON entry and copies it to the
// clipboard without mutating the stored original entry.
func (a *App) CopyFormattedJSON(e clip.Entry) {
	pretty, ok := clip.FormatJSON(e.Text)
	if !ok {
		return
	}
	a.CopyRawText(pretty, i18n.T("Formatted JSON copied to clipboard"))
}

// ActivateIndex activates the 0-based entry in the currently filtered list.
func (a *App) ActivateIndex(index int, dismiss bool) {
	items := a.Items.Peek()
	if index < 0 || index >= len(items) {
		return
	}
	a.SelectID(items[index].ID)
	a.ActivateEntry(items[index], dismiss)
}

// BeginEdit opens the Detail drawer (if closed) and enters multiline text edit mode.
func (a *App) BeginEdit(e clip.Entry) {
	if fresh, ok := a.Store.Get(e.ID); ok {
		e = fresh
	}
	if e.ID == "" || e.Kind == clip.KindImage || e.Kind == clip.KindFiles {
		return
	}
	a.SelectID(e.ID)
	a.EditDraft.Set(e.Text)
	a.DetailOpen.Set(true)
	a.Editing.Set(true)
}

// CommitEdit saves the edited text back to the store and exits edit mode cleanly.
func (a *App) CommitEdit(id string) {
	draft := a.EditDraft.Peek()
	if strings.TrimSpace(draft) == "" {
		a.ShowToast(i18n.T("Content cannot be empty"), true)
		return
	}
	if _, ok, err := a.Store.UpdateText(id, draft); err == nil && ok {
		a.Editing.Set(false)
		a.RefreshItems()
		a.ShowToast(i18n.T("Content updated"), false)
		a.FocusSearch()
	}
}

// TogglePinEntry flips pin status on id.
func (a *App) TogglePinEntry(id string) {
	updated, ok, err := a.Store.TogglePin(id)
	if err != nil || !ok {
		return
	}
	a.RefreshItems()
	if updated.Pinned {
		a.ShowToast(i18n.T("Pinned item"), false)
	} else {
		a.ShowToast(i18n.T("Unpinned item"), false)
	}
}

// SaveAlias updates the searchable alias for any entry (available without forcing pin first).
func (a *App) SaveAlias(id, alias string) {
	if _, ok, err := a.Store.SetAlias(id, alias); err != nil || !ok {
		return
	}
	a.RefreshItems()
	a.ShowToast(i18n.T("Alias saved"), false)
}

// DeleteEntry protects pinned items from accidental deletion and deletes
// unpinned items with 7-second Undo support.
func (a *App) DeleteEntry(id string) {
	entry, exists := a.Store.Get(id)
	if !exists {
		return
	}
	if entry.Pinned {
		a.ShowToast(i18n.T("Unpin this item before deleting"), true)
		return
	}

	items := a.Items.Peek()
	nextSel := ""
	origIdx := 0
	for i, e := range items {
		if e.ID == id {
			origIdx = i
			if i+1 < len(items) {
				nextSel = items[i+1].ID
			} else if i-1 >= 0 {
				nextSel = items[i-1].ID
			}
			break
		}
	}

	var imgCopy []byte
	if entry.Kind == clip.KindImage {
		if raw, err := a.ReadEntryImage(entry); err == nil {
			imgCopy = raw
		}
	}

	ok, err := a.Store.Delete(id)
	if err != nil || !ok {
		return
	}
	a.mu.Lock()
	a.lastDeleted = &deletedRecord{entry: entry, imgBytes: imgCopy, index: origIdx}
	if a.undoTimer != nil {
		a.undoTimer.Stop()
	}
	if a.Dispatch != nil {
		a.undoTimer = time.AfterFunc(8*time.Second, func() {
			a.mu.Lock()
			a.lastDeleted = nil
			a.mu.Unlock()
		})
	}
	a.mu.Unlock()

	a.Editing.Set(false)
	if a.DetailOpen.Peek() && nextSel == "" {
		a.DetailOpen.Set(false)
	}
	a.evictImageBitmap(id)
	a.SelectedID.Set(nextSel)
	a.RefreshItems()
	a.showToastInternal(i18n.T("Deleted item"), false, true)
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
}

// UndoDelete restores the most recently deleted unpinned entry.
func (a *App) UndoDelete() bool {
	a.mu.Lock()
	rec := a.lastDeleted
	a.lastDeleted = nil
	if a.undoTimer != nil {
		a.undoTimer.Stop()
		a.undoTimer = nil
	}
	a.mu.Unlock()
	if rec == nil {
		return false
	}
	if rec.entry.Kind == clip.KindImage && len(rec.imgBytes) > 0 && a.Demo {
		a.mu.Lock()
		a.demoImages[rec.entry.ID] = rec.imgBytes
		a.mu.Unlock()
	}
	if err := a.Store.Restore(rec.entry, rec.imgBytes, rec.index); err != nil {
		return false
	}
	a.SelectedID.Set(rec.entry.ID)
	a.RefreshItems()
	a.ShowToast(i18n.T("Restored deleted item"), false)
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
	return true
}

// RequestClearUnpinned opens the confirmation modal in the main panel (e.g. from tray).
func (a *App) RequestClearUnpinned() {
	st := a.Store.Stats()
	if st.Total-st.Pinned <= 0 {
		a.ShowToast(i18n.T("No unpinned items to clear"), false)
		return
	}
	a.ConfirmClearOpen.Set(true)
}

// RequestClearUnpinnedFromSettings opens confirmation directly inside the Settings window.
func (a *App) RequestClearUnpinnedFromSettings() {
	st := a.Store.Stats()
	if st.Total-st.Pinned <= 0 {
		a.ShowSettingsToast(i18n.T("No unpinned items to clear"), false)
		return
	}
	a.SettingsConfirmClear.Set(true)
}

// ClearUnpinned removes all non-pinned entries and notifies both windows cleanly.
func (a *App) ClearUnpinned() {
	fromSettings := a.SettingsConfirmClear.Peek()
	a.ConfirmClearOpen.Set(false)
	a.SettingsConfirmClear.Set(false)
	if _, err := a.Store.ClearUnpinned(); err != nil {
		return
	}
	a.mu.Lock()
	a.lastDeleted = nil
	a.mu.Unlock()
	a.Editing.Set(false)
	a.DetailOpen.Set(false)
	a.ReleaseImageCache()
	a.RefreshItems()
	a.FocusSearch()
	if fromSettings {
		a.ShowSettingsToast(i18n.T("Cleared unpinned history"), false)
	} else {
		a.ShowToast(i18n.T("Cleared unpinned history"), false)
	}
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
}

// TogglePause pauses or resumes clipboard history recording.
func (a *App) TogglePause() {
	next := !a.Paused.Peek()
	a.Paused.Set(next)
	if a.OnTraySync != nil {
		a.OnTraySync()
	}
}

// SaveSettingsOnly persists settings and bumps SettingsRev WITHOUT triggering a
// root view rebuild (keeping settings scroll position and sliders rock-steady).
func (a *App) SaveSettingsOnly() {
	a.Settings = a.Settings.Normalize()
	a.AutoPasteSig.Set(a.Settings.AutoPaste)
	a.ClickActionSig.Set(a.Settings.ClickAction)
	if a.SettingsStore != nil {
		_ = a.SettingsStore.Save(a.Settings)
	}
	a.BumpSettings()
}

// SaveSettingsAndRefreshVisuals persists settings and bumps ThemeRev (used only
// when theme, accent, font, or display language changes).
func (a *App) SaveSettingsAndRefreshVisuals() {
	a.Settings = a.Settings.Normalize()
	a.AutoPasteSig.Set(a.Settings.AutoPaste)
	a.ClickActionSig.Set(a.Settings.ClickAction)
	if a.SettingsStore != nil {
		_ = a.SettingsStore.Save(a.Settings)
	}
	a.BumpTheme()
}

// ReadEntryImage reads PNG bytes from disk (or demo memory store).
func (a *App) ReadEntryImage(e clip.Entry) ([]byte, error) {
	a.mu.Lock()
	if raw, ok := a.demoImages[e.ID]; ok {
		a.mu.Unlock()
		return raw, nil
	}
	a.mu.Unlock()
	return a.Store.ReadImageBytes(e)
}

// EntryBitmap lazily decodes and caches a preview bitmap (max 640px) for an image entry.
func (a *App) EntryBitmap(e clip.Entry) *ui.Bitmap {
	return a.decodeCachedBitmap(e, a.imgCache, 640)
}

// EntryThumb lazily decodes and caches a crisp 360px card thumbnail for the card stream.
func (a *App) EntryThumb(e clip.Entry) *ui.Bitmap {
	return a.decodeCachedBitmap(e, a.thumbCache, 360)
}

func (a *App) decodeCachedBitmap(e clip.Entry, cache map[string]*ui.Bitmap, maxDim int) *ui.Bitmap {
	if e.Kind != clip.KindImage {
		return nil
	}
	a.mu.Lock()
	if bmp, ok := cache[e.ID]; ok {
		a.mu.Unlock()
		return bmp
	}
	a.mu.Unlock()

	raw, err := a.ReadEntryImage(e)
	if err != nil || len(raw) == 0 {
		return nil
	}
	bmp, err := ui.DecodeBitmapScaled(raw, maxDim)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	cache[e.ID] = bmp
	a.mu.Unlock()
	return bmp
}

func (a *App) evictImageBitmap(id string) {
	a.mu.Lock()
	delete(a.imgCache, id)
	delete(a.thumbCache, id)
	a.mu.Unlock()
}

// ReleaseImageCache frees all decoded preview & thumbnail bitmaps when the panel hides.
func (a *App) ReleaseImageCache() {
	a.mu.Lock()
	clear(a.imgCache)
	clear(a.thumbCache)
	a.mu.Unlock()
}

// SeedDemo populates representative clipboard entries (text, JSON, HTML, link,
// color, files, image) for --demo previews and visual regression tests.
func (a *App) SeedDemo() {
	a.Demo = true
	entries := []struct {
		text  string
		html  string
		app   string
		alias string
		pin   bool
	}{
		{"GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags mygo_nowebview -ldflags=\"-s -w -H=windowsgui\" .", "", "WindowsTerminal.exe", "win-build", true},
		{"#5E8BFF", "", "Code.exe", "arc-blue", true},
		{`{"service":"lite-clip","version":"0.1.0","features":["instant-search","privacy-guard","zero-webview"]}`, "", "Code.exe", "", false},
		{"https://github.com/11ximi/lite-wsl", `<a href="https://github.com/11ximi/lite-wsl">Lite WSL</a>`, "chrome.exe", "", false},
		{"SELECT id, name, updated_at\nFROM deployments\nWHERE status = 'ready'\nORDER BY updated_at DESC\nLIMIT 20;", "", "Code.exe", "", false},
	}
	for i := len(entries) - 1; i >= 0; i-- {
		it := entries[i]
		e, ok, _ := a.Store.AddTextWithHTML(it.text, it.html, it.app)
		if ok && it.pin {
			_, _, _ = a.Store.SetAlias(e.ID, it.alias)
		}
	}
	_, _, _ = a.Store.AddFiles([]string{`D:\Releases\LiteClip-0.1.0-windows-amd64.exe`, `D:\Releases\SHA256SUMS.txt`}, "explorer.exe")
	demoPNG := renderDemoCardPNG()
	if e, ok, err := a.Store.AddImage(demoPNG, "explorer.exe"); err == nil && ok {
		a.mu.Lock()
		a.demoImages[e.ID] = demoPNG
		a.mu.Unlock()
	}
	a.RefreshItems()
}

func renderDemoCardPNG() []byte {
	const w, h = 360, 200
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tx := float64(x) / float64(w)
			ty := float64(y) / float64(h)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(24 + tx*42),
				G: uint8(30 + ty*62),
				B: uint8(58 + tx*135),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func formatFilterLabel(cat clip.FilterKind) string {
	switch cat {
	case clip.FilterPinned:
		return i18n.T("Pinned")
	case clip.FilterText:
		return i18n.T("Text")
	case clip.FilterImage:
		return i18n.T("Image")
	case clip.FilterLink:
		return i18n.T("Link")
	case clip.FilterFiles:
		return i18n.T("Files")
	default:
		return i18n.T("All")
	}
}

func entryKindIcon(k clip.Kind) string {
	switch k {
	case clip.KindImage:
		return "image"
	case clip.KindLink:
		return "link"
	case clip.KindColor:
		return "palette"
	case clip.KindFiles:
		return "folder"
	default:
		return "file-text"
	}
}

func entryDisplayTitle(e clip.Entry) string {
	if e.Alias != "" {
		return e.Alias
	}
	switch e.Kind {
	case clip.KindImage:
		return i18n.Tf("Image %dx%d", e.ImageWidth, e.ImageHeight)
	case clip.KindFiles:
		return i18n.Tf("%d files", len(e.Files))
	case clip.KindColor:
		return i18n.Tf("Color · %s", strings.ToUpper(e.ColorHex))
	case clip.KindLink:
		if u, err := url.Parse(strings.TrimSpace(e.Text)); err == nil && u.Host != "" {
			return i18n.Tf("Link · %s", u.Host)
		}
		return i18n.T("Link")
	}
	if clip.CanFormatJSON(e.Text) {
		return i18n.Tf("JSON · %d chars", e.CharCount())
	}
	if lines := e.LineCount(); lines > 1 {
		return i18n.Tf("Code · %d lines", lines)
	}
	return i18n.Tf("Text · %d chars", e.CharCount())
}
