package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ximi/lite-ui/components"
	"github.com/11ximi/lite-ui/icons"
	"github.com/11ximi/lite-ui/motion"
	"github.com/11ximi/lite-ui/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

const previewTextDisplayLimit = 32 << 10

// View mounts Lite Clip's compact, zero-friction floating Arc Glass clipboard panel.
func (a *App) View() {
	c := ui.Current()
	a.registerShortcuts()

	type themeKey struct {
		rev          uint64
		dark         bool
		vib          bool
		reduceMotion bool
		textScale    float32
	}

	ui.DynamicOn(func() themeKey {
		prefs := c.Preferences()
		sysDark := c.Theme().Dark
		if a.SystemDark != nil {
			sysDark = a.SystemDark()
		}
		return themeKey{
			rev:          a.ThemeRev.Get(),
			dark:         sysDark,
			vib:          c.Vibrancy().Get(),
			reduceMotion: prefs.ReduceMotion,
			textScale:    prefs.TextScale,
		}
	}, func(k themeKey) {
		d := a.Tokens(k.dark)
		tokens.ApplyTheme(c, d, a.UIFontStack())

		shellBg := func() s.Color {
			return tokens.ShellChromeWith(d, a.MaterialModeSig.Get(), a.MaterialOpacitySig.Get(), k.vib, true)
		}
		c.Root().Style(s.Background(func() s.Color {
			if k.vib || a.MaterialModeSig.Get() == tokens.MaterialTransparent {
				return s.Transparent
			}
			return shellBg()
		}))

		root := ui.Column().Key("clip-root").Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Background(shellBg), s.Radius(func() float32 { return a.windowRadius() }),
			s.BorderWidth(1), s.BorderColor(d.CardBorder),
			s.Overflow(s.Clip),
		)
		root.Children(func() {
			a.viewHeader(d, k.vib)
			a.viewHotkeyBanner(d)
			a.viewSearchAndFilters(d, k.vib)

			// Main content: compact vertical card stream OR smooth Detail/Edit drawer.
			ui.Column().Key("clip-body").Style(
				s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip),
			).Children(func() {
				ui.Show(func() bool { return a.DetailOpen.Get() }, func() {
					a.viewDetailDrawer(d, k.vib)
				}, func() {
					a.viewCardStream(d, k.vib)
				})
			})

			a.viewFooter(d)
		})

		// Top-layer floating toast banner (with inline Undo button after delete).
		ui.Show(func() bool { return a.Toast.Get() != "" }, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(36), s.Left(12), s.Right(12),
			).Children(func() {
				ui.Dynamic(func() {
					msg := a.Toast.Get()
					if msg == "" {
						return
					}
					if !a.UndoAvailable.Get() {
						components.Notice(d, msg, a.ToastErr.Get())
						return
					}
					ui.Row().Style(
						s.Width(s.Fill), s.Gap(8), s.Padding(7, 10, 7, 12), s.Radius(tokens.RowRadius),
						s.Background(d.Surface), s.BorderWidth(1), s.BorderColor(d.Line2),
						s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: -4, Color: d.CardShadow}),
						s.Align(s.Center), motion.ErrorBannerTransition(),
					).Children(func() {
						if svg := icons.Get("info"); svg != nil {
							ui.Icon(svg).Style(s.FontSize(tokens.IconSm), s.TextColor(d.Accent), s.NoShrink(true))
						}
						ui.Text(msg).Style(
							s.FontSize(tokens.Scaled(tokens.MetaSize)), s.TextColor(d.Text),
							s.Grow(1), s.MinWidth(0), s.SingleLine(true),
						)
						components.ActionButton(d, components.ButtonPrimary, "toast-undo", i18n.T("Undo"), "refresh").
							Style(s.MinHeight(24), s.Padding(2, 8)).
							OnClick(func() { a.UndoDelete() })
					})
				})
			})
		})

		a.viewConfirmClearModal(d, a.ConfirmClearOpen)
	})
}

func (a *App) modalActive() bool {
	return a.ConfirmClearOpen.Peek()
}

func (a *App) secondaryInputFocused() bool {
	if a.Editing.Peek() {
		return true
	}
	return a.aliasInput.Valid() && a.aliasInput.Focused()
}

func (a *App) registerShortcuts() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.ConfirmClearOpen.Peek() {
			a.ConfirmClearOpen.Set(false)
			a.FocusSearch()
			return
		}
		if a.Editing.Peek() {
			a.Editing.Set(false)
			a.FocusSearch()
			return
		}
		if a.aliasInput.Valid() && a.aliasInput.Focused() {
			a.FocusSearch()
			return
		}
		if a.DetailOpen.Peek() {
			a.CloseDetail()
			return
		}
		if a.Query.Peek() != "" {
			a.Query.Set("")
			a.RefreshItems()
			a.FocusSearch()
			return
		}
		if a.HidePanel != nil {
			a.HidePanel()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		a.OpenSettings()
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if !a.modalActive() && !a.Editing.Peek() {
			if a.DetailOpen.Peek() {
				a.DetailOpen.Set(false)
			}
			a.FocusSearch()
		}
	})
	// Space toggles Quick Preview when search is empty and not editing text.
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if a.searchInput.Valid() && a.searchInput.Focused() && a.Query.Peek() != "" {
			return
		}
		if a.DetailOpen.Peek() {
			a.CloseDetail()
		} else if a.SelectedID.Peek() != "" {
			a.OpenDetail("")
		}
	})
	// Save inline edit with Ctrl+Enter or Ctrl+S.
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() {
		if !a.modalActive() && a.Editing.Peek() {
			if id := a.SelectedID.Peek(); id != "" {
				a.CommitEdit(id)
			}
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !a.modalActive() && a.Editing.Peek() {
			if id := a.SelectedID.Peek(); id != "" {
				a.CommitEdit(id)
			}
		}
	})
	// Global Enter activates selected item cleanly.
	ui.Shortcut(0, ui.KeyEnter, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if e, ok := a.Store.Get(a.SelectedID.Peek()); ok {
			a.ActivateEntry(e, true)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyC, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if a.searchInput.Valid() && a.searchInput.Focused() && a.Query.Peek() != "" {
			return
		}
		if e, ok := a.Store.Get(a.SelectedID.Peek()); ok {
			a.ActivateEntry(e, false)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if a.searchInput.Valid() && a.searchInput.Focused() && a.Query.Peek() != "" {
			return
		}
		a.UndoDelete()
	})
	ui.Shortcut(ui.Cmd, ui.KeyP, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if id := a.SelectedID.Peek(); id != "" {
			a.TogglePinEntry(id)
		}
	})
	ui.Shortcut(0, ui.KeyDown, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() {
			a.MoveSelection(1)
		}
	})
	ui.Shortcut(0, ui.KeyUp, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() {
			a.MoveSelection(-1)
		}
	})
	ui.Shortcut(0, ui.KeyHome, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() && (!a.searchInput.Valid() || !a.searchInput.Focused() || a.Query.Peek() == "") {
			a.SelectEdge(false)
		}
	})
	ui.Shortcut(0, ui.KeyEnd, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() && (!a.searchInput.Valid() || !a.searchInput.Focused() || a.Query.Peek() == "") {
			a.SelectEdge(true)
		}
	})
	ui.Shortcut(0, ui.KeyTab, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() {
			a.CycleFilter(false)
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyTab, func() {
		if !a.modalActive() && !a.secondaryInputFocused() && !a.DetailOpen.Peek() {
			a.CycleFilter(true)
		}
	})
	ui.Shortcut(0, ui.KeyDelete, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if a.searchInput.Valid() && a.searchInput.Focused() && a.Query.Peek() != "" {
			return
		}
		if id := a.SelectedID.Peek(); id != "" {
			a.DeleteEntry(id)
		}
	})
	ui.Shortcut(ui.Shift, ui.KeyEnter, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if e, ok := a.Store.Get(a.SelectedID.Peek()); ok {
			a.ActivateEntry(e, false)
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() {
		if a.modalActive() || a.secondaryInputFocused() {
			return
		}
		if e, ok := a.Store.Get(a.SelectedID.Peek()); ok {
			if e.Kind == clip.KindFiles {
				a.ActivateEntryWith(e, ActivatePathsAsText, true)
			} else {
				a.ActivateEntryWith(e, ActivateFormatted, true)
			}
		}
	})
	numKeys := []ui.Key{
		ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5,
		ui.Key6, ui.Key7, ui.Key8, ui.Key9,
	}
	for i, key := range numKeys {
		idx := i
		ui.Shortcut(ui.Alt, key, func() {
			if !a.modalActive() && !a.secondaryInputFocused() {
				a.ActivateIndex(idx, true)
			}
		})
	}
}

func (a *App) viewHeader(d tokens.Tokens, _ bool) {
	ui.Row().Key("clip-header").Style(
		s.Width(s.Fill), s.Height(40), s.Padding(6, 10, 2, 12), s.Gap(4),
		s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		// Generous full-width drag region covering logo + empty titlebar chrome.
		ui.Row().Key("clip-drag").Style(
			s.Grow(1), s.Height(s.Fill), s.Gap(7), s.Align(s.Center),
		).DragWindow().Children(func() {
			if src := BrandIcon(); src != nil {
				ui.Image(func() ui.ImageSource { return src }).Style(
					s.Width(18), s.Height(18), s.Radius(4), s.Overflow(s.Clip), s.NoShrink(true),
				)
			} else if svg := icons.Get("clipboard"); svg != nil {
				ui.Icon(svg).Style(s.FontSize(tokens.IconMd), s.TextColor(d.Accent), s.NoShrink(true))
			}
			ui.Text(i18n.T("Lite Clip")).Style(
				s.FontSize(tokens.BodySize), s.FontWeight(600), s.TextColor(d.Text), s.SingleLine(true),
			)
			if a.Demo {
				// Subtle neutral tag that never collides with active accent filter pills.
				ui.Text(i18n.T("Demo")).Style(
					s.FontSize(10), s.FontWeight(500), s.TextColor(d.Text3),
					s.Background(d.SubtleFill), s.BorderWidth(1), s.BorderColor(d.Line2),
					s.Padding(1, 6), s.Radius(tokens.PillRadius), s.SingleLine(true), s.NoShrink(true),
				)
			}
			ui.Show(func() bool { return a.Paused.Get() }, func() {
				components.Badge(i18n.T("Recording paused"), d.Warning, d.WarningSoft)
			})
		})

		// Keep-window-open lock toggle for consecutive multi-paste sessions.
		lockBtn := ui.ButtonBase().Key("clip-keep-open").
			Label(func() string {
				if a.KeepOpen.Get() {
					return i18n.T("Unlock window")
				}
				return i18n.T("Keep window open")
			}).
			Tooltip(func() string {
				if a.KeepOpen.Get() {
					return i18n.T("Unlock window")
				}
				return i18n.T("Keep window open")
			}).
			Style(
				s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(tokens.ControlRadius),
				s.Background(func() s.Color {
					if a.KeepOpen.Get() {
						return d.AccentSoft
					}
					return s.Transparent
				}),
				s.TextColor(func() s.Color {
					if a.KeepOpen.Get() {
						return d.Accent
					}
					return d.Text3
				}),
				s.Hover(s.Background(d.HoverSurface), s.TextColor(d.Text)),
				motion.HoverOutTransition(),
			).
			OnClick(func() { a.ToggleKeepOpen() })
		motion.ApplyPressScale(lockBtn)
		lockBtn.Children(func() {
			ui.Show(func() bool { return a.KeepOpen.Get() }, func() {
				if svg := icons.Get("lock"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(tokens.IconSm))
				}
			}, func() {
				if svg := icons.Get("unlock"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(tokens.IconSm))
				}
			})
		})

		// Pause / Resume recording button.
		pauseBtn := ui.ButtonBase().Key("clip-pause").
			Label(func() string {
				if a.Paused.Get() {
					return i18n.T("Resume recording")
				}
				return i18n.T("Pause recording")
			}).
			Tooltip(func() string {
				if a.Paused.Get() {
					return i18n.T("Resume recording")
				}
				return i18n.T("Pause recording")
			}).
			Style(
				s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(tokens.ControlRadius),
				s.Background(func() s.Color {
					if a.Paused.Get() {
						return d.WarningSoft
					}
					return s.Transparent
				}),
				s.TextColor(func() s.Color {
					if a.Paused.Get() {
						return d.Warning
					}
					return d.Text3
				}),
				s.Hover(s.Background(d.HoverSurface), s.TextColor(d.Text)),
				motion.HoverOutTransition(),
			).
			OnClick(func() { a.TogglePause() })
		motion.ApplyPressScale(pauseBtn)
		pauseBtn.Children(func() {
			ui.Show(func() bool { return a.Paused.Get() }, func() {
				if svg := icons.Get("play"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(tokens.IconSm))
				}
			}, func() {
				if svg := icons.Get("pause"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(tokens.IconSm))
				}
			})
		})

		components.IconButton(d, i18n.T("Settings"), "settings").Key("clip-settings-btn").
			Tooltip(i18n.T("Settings")+" (Ctrl+,)").
			Style(s.Width(28), s.Height(28)).
			OnClick(func() { a.OpenSettings() })

		components.IconButton(d, i18n.T("Close"), "close").Key("clip-close-btn").
			Tooltip(i18n.T("Close")+" (Esc)").
			Style(s.Width(28), s.Height(28)).
			OnClick(func() {
				if a.HidePanel != nil {
					a.HidePanel()
				}
			})
	})
}

func (a *App) viewHotkeyBanner(d tokens.Tokens) {
	ui.Show(func() bool { return a.HotkeyError.Get() != "" }, func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(4, 10, 2, 10), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				if msg := a.HotkeyError.Get(); msg != "" {
					components.Notice(d, msg, true)
				}
			})
		})
	})
}

func (a *App) viewSearchAndFilters(d tokens.Tokens, vib bool) {
	fieldBg := d.FieldBg
	if vib {
		if d.Dark {
			fieldBg = s.RGBA(d.FieldBg.R, d.FieldBg.G, d.FieldBg.B, 0.58)
		} else {
			fieldBg = s.RGBA(d.Surface.R, d.Surface.G, d.Surface.B, 0.85)
		}
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(4, 10, 6, 10), s.Gap(7), s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(d.Line1),
	).Children(func() {
		// Prominent full-width search bar with crisp focus ring in both Light & Dark modes.
		var box ui.Element
		box = ui.Row().Key("clip-search-box").Ref(&box).Style(
			s.Width(s.Fill), s.Height(34), s.Padding(0, 8, 0, 10), s.Gap(7),
			s.Radius(tokens.RowRadius), s.Background(fieldBg),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if box.Valid() && box.FocusWithin() {
					return d.Accent
				}
				return d.Line2
			}),
			s.Align(s.Center),
		)
		box.Children(func() {
			if svg := icons.Get("search"); svg != nil {
				ui.Icon(svg).Style(s.FontSize(tokens.IconSm), s.TextColor(d.Text3), s.NoShrink(true))
			}
			inp := ui.TextInputBase(a.Query)
			inp.Placeholder(i18n.T("Search clipboard history…"))
			inp.OnSubmit(func() {
				if e, ok := a.Store.Get(a.SelectedID.Peek()); ok {
					a.ActivateEntry(e, true)
				}
			})
			inp.Ref(&a.searchInput).
				AutoFocus().
				Key("clip-search").
				Label(i18n.T("Search clipboard history…")).
				Style(
					s.Grow(1), s.MinWidth(0), s.FontSize(tokens.Scaled(tokens.BodySize)),
					s.TextColor(d.Text), s.Background(s.Transparent), s.BorderWidth(0),
				).
				OnChange(func() {
					if a.DetailOpen.Peek() {
						a.DetailOpen.Set(false)
					}
					a.RefreshItems()
				})
			ui.Show(func() bool { return a.Query.Get() != "" }, func() {
				components.IconButton(d, i18n.T("Clear search"), "close").Key("clip-search-clear").
					Style(s.Width(20), s.Height(20)).
					OnClick(func() {
						a.Query.Set("")
						a.RefreshItems()
						a.FocusSearch()
					})
			})
		})

		// Compact single-row filter pills (hidden when Detail drawer is open to maximize space).
		ui.Show(func() bool { return !a.DetailOpen.Get() }, func() {
			filters := []clip.FilterKind{
				clip.FilterAll,
				clip.FilterPinned,
				clip.FilterText,
				clip.FilterImage,
				clip.FilterLink,
				clip.FilterFiles,
			}
			ui.Row().Key("clip-filters").Style(
				s.Width(s.Fill), s.Gap(4), s.Align(s.Center), s.Wrap(true),
			).Children(func() {
				for _, f := range filters {
					cat := f
					label := formatFilterLabel(cat)
					active := func() bool { return a.Filter.Get() == cat }
					btn := ui.ButtonBase().Key("filter-"+string(cat)).Label(label).AccessSelected(active).Style(
						s.Height(24), s.Padding(0, 9), s.Radius(tokens.PillRadius),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(func() s.Color {
							if active() {
								return d.AccentSoft
							}
							return s.Transparent
						}),
						s.TextColor(func() s.Color {
							if active() {
								return d.Accent
							}
							return d.Text3
						}),
						s.Hover(s.Background(d.HoverSurface), s.TextColor(d.Text)),
						motion.HoverOutTransition(),
					).OnClick(func() {
						a.Filter.Set(cat)
						a.RefreshItems()
						if a.listScroll != nil {
							a.listScroll.ScrollTo(0, 0)
						}
						a.FocusSearch()
					})
					btn.Children(func() {
						ui.Text(label).Style(
							s.FontSize(tokens.Scaled(tokens.CaptionSize)), s.SingleLine(true),
							s.FontWeight(func() s.Weight {
								if active() {
									return 600
								}
								return 500
							}),
						)
					})
				}
			})
		})
	})
}

func (a *App) viewCardStream(d tokens.Tokens, vib bool) {
	cardBg := tokens.CardGlassBg(d, a.Settings.WindowMaterial, vib, false)

	ui.Show(func() bool { return len(a.Items.Get()) == 0 }, func() {
		ui.Column().Style(
			s.Grow(1), s.Width(s.Fill), s.Padding(28), s.Gap(8),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			if svg := icons.Get("clipboard"); svg != nil {
				ui.Icon(svg).Style(s.FontSize(tokens.IconEmpty), s.TextColor(d.Text4))
			}
			ui.Text(func() string {
				if a.TotalCount.Get() == 0 {
					return i18n.T("No clipboard history yet")
				}
				return i18n.T("No matching items")
			}).Style(s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(600), s.TextColor(d.Text2))
			ui.Text(func() string {
				if a.TotalCount.Get() == 0 {
					return i18n.T("Copy any text, link, file, or screenshot and it shows here.")
				}
				return i18n.T("Try a different keyword or switch the filter above.")
			}).Style(
				s.FontSize(tokens.Scaled(tokens.CaptionSize)), s.TextColor(d.Text3),
				s.TextAlign(s.Center), s.LineHeight(1.45),
			)
		})
	}, func() {
		type indexedEntry struct {
			entry clip.Entry
			idx   int
			tick  uint64
		}
		// Right padding 14px ensures the scrollbar NEVER overlaps card borders.
		ui.Column().Key("clip-list-scroll").TrackScroll(a.listScroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(8, 14, 12, 10), s.Gap(7),
		).Children(func() {
			ui.For(func() []indexedEntry {
				items := a.Items.Get()
				tick := a.ClockTick.Get()
				out := make([]indexedEntry, len(items))
				for i, e := range items {
					out[i] = indexedEntry{entry: e, idx: i, tick: tick}
				}
				return out
			}, func(ie indexedEntry) string {
				return fmt.Sprintf("%s|%d|%t|%s|%s|%d|%d",
					ie.entry.ID, ie.idx, ie.entry.Pinned, ie.entry.Alias,
					ie.entry.Hash, ie.entry.UpdatedAt.UnixNano(), ie.tick)
			}, func(ie indexedEntry) {
				a.viewEntryCard(d, cardBg, ie.entry, ie.idx)
			})
		})
	})
}

func (a *App) viewEntryCard(d tokens.Tokens, cardBg s.Color, e clip.Entry, idx int) {
	entryID := e.ID
	selected := func() bool { return a.SelectedID.Get() == entryID }

	summary := e.Summary(80)
	if e.Kind == clip.KindImage {
		summary = i18n.Tf("Image %dx%d", e.ImageWidth, e.ImageHeight)
	}
	cardLabel := summary
	if e.Alias != "" {
		cardLabel = e.Alias + " — " + summary
	}

	var cardEl ui.Element
	cardEl = ui.Column().Key("card-"+entryID).Ref(&cardEl).Style(
		s.Width(s.Fill), s.Radius(tokens.CardRadius), s.Overflow(s.Clip), s.NoShrink(true),
		s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if selected() {
				if d.Dark {
					return d.RowSelectedBorder
				}
				return d.Accent
			}
			return d.Line2
		}),
		s.Background(func() s.Color {
			if selected() {
				return d.RowSelected
			}
			return cardBg
		}),
		s.Hover(s.BorderColor(d.Line3)),
		motion.HoverOutTransition(),
	).ContextMenu(func(m *ui.Menu) {
		live, ok := a.Store.Get(entryID)
		if !ok {
			return
		}
		a.SelectID(entryID)
		pasteLbl := i18n.T("Paste")
		copyLbl := i18n.T("Copy")
		if live.Kind == clip.KindFiles {
			pasteLbl = i18n.T("Paste files")
			copyLbl = i18n.T("Copy paths")
		}
		m.Item(pasteLbl).OnClick(func() { a.ActivateEntry(live, true) })
		m.Item(copyLbl).OnClick(func() {
			if live.Kind == clip.KindFiles {
				a.ActivateEntryWith(live, ActivatePathsAsText, false)
			} else {
				a.ActivateEntry(live, false)
			}
		})
		if live.HTML != "" && live.Kind != clip.KindImage && live.Kind != clip.KindFiles {
			m.Item(i18n.T("Paste formatted")).OnClick(func() { a.ActivateEntryWith(live, ActivateFormatted, true) })
		}
		if clip.CanFormatJSON(live.Text) {
			m.Item(i18n.T("Copy formatted JSON")).OnClick(func() { a.CopyFormattedJSON(live) })
		}
		if live.Kind == clip.KindText && live.LineCount() > 1 {
			m.Item(i18n.T("Single line")).OnClick(func() { a.ActivateEntryWith(live, ActivateSingleLine, true) })
		}
		m.Separator()
		m.Item(i18n.T("Preview")).OnClick(func() { a.OpenDetail(entryID) })
		if live.Kind != clip.KindImage && live.Kind != clip.KindFiles {
			m.Item(i18n.T("Edit")).OnClick(func() { a.BeginEdit(live) })
		}
		pinLbl := i18n.T("Pin")
		if live.Pinned {
			pinLbl = i18n.T("Unpin")
		}
		m.Item(pinLbl).OnClick(func() { a.TogglePinEntry(entryID) })
		if live.Kind == clip.KindImage && a.SaveImage != nil {
			m.Item(i18n.T("Save PNG…")).OnClick(func() { a.SaveImage(live) })
		}
		if live.Kind == clip.KindLink && a.OpenURL != nil {
			m.Item(i18n.T("Open link")).OnClick(func() { a.OpenURL(strings.TrimSpace(live.Text)) })
		}
		m.Separator()
		m.Item(i18n.T("Delete")).Danger().Disabled(live.Pinned).OnClick(func() { a.DeleteEntry(entryID) })
	})
	a.cardElems[entryID] = cardEl

	cardEl.Children(func() {
		// Card top meta & quick-action bar (sibling buttons — zero nested ButtonBase!).
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(6, 8, 3, 10), s.Gap(5), s.Align(s.Center),
		).Children(func() {
			if e.Pinned {
				if svg := icons.Get("pin"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(11), s.TextColor(d.Accent), s.NoShrink(true))
				}
			} else if svg := icons.Get(entryKindIcon(e.Kind)); svg != nil {
				ui.Icon(svg).Style(s.FontSize(12), s.TextColor(d.Text3), s.NoShrink(true))
			}

			if e.Alias != "" {
				ui.Text(e.Alias).Style(
					s.FontSize(10.5), s.FontWeight(600),
					s.TextColor(d.Accent), s.Background(d.AccentSoft),
					s.Padding(1, 5), s.Radius(4), s.SingleLine(true), s.NoShrink(true),
				)
			}

			src := e.SourceApp
			if src == "" {
				src = i18n.T("Unknown app")
			}
			ui.Text(src+" · "+i18n.Ago(e.UpdatedAt, a.Now())).Style(
				s.FontSize(11), s.TextColor(d.Text3), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
			)

			if e.HTML != "" {
				ui.Text(i18n.T("HTML")).Style(
					s.FontSize(10), s.TextColor(d.Accent), s.Background(d.AccentSoft),
					s.Padding(0, 4), s.Radius(3), s.SingleLine(true), s.NoShrink(true),
				)
			}
			if e.Kind == clip.KindFiles && len(e.Files) > 1 {
				ui.Text(fmt.Sprintf("+%d", len(e.Files)-1)).Style(
					s.Font(tokens.DefaultMonoFont), s.FontSize(10), s.FontWeight(600),
					s.TextColor(d.Accent), s.Background(d.AccentSoft),
					s.Padding(0, 4), s.Radius(3), s.SingleLine(true), s.NoShrink(true),
				)
			}

			if idx >= 0 && idx < 9 {
				ui.Text(fmt.Sprintf("Alt+%d", idx+1)).Style(
					s.Font(tokens.DefaultMonoFont), s.FontSize(10),
					s.TextColor(d.Text4), s.Background(d.SubtleFill),
					s.Padding(1, 4), s.Radius(4), s.SingleLine(true), s.NoShrink(true),
				)
			}

			// Compact non-nested quick actions: Pin, Preview/Edit, Copy-only, Delete.
			pinLabel := i18n.T("Pin")
			if e.Pinned {
				pinLabel = i18n.T("Unpin")
			}
			pinBtn := components.IconButton(d, pinLabel, "pin").Key("pin-"+entryID).
				Style(s.Width(22), s.Height(22)).
				OnClick(func() {
					a.TogglePinEntry(entryID)
					a.FocusSearch()
				})
			if e.Pinned {
				pinBtn.Style(s.TextColor(d.Accent), s.Background(d.AccentSoft))
			}

			components.IconButton(d, i18n.T("Preview"), "eye").Key("preview-"+entryID).
				Style(s.Width(22), s.Height(22)).
				OnClick(func() { a.OpenDetail(entryID) })

			if !e.Pinned {
				components.DangerIconButton(d, i18n.T("Delete"), "trash").Key("del-"+entryID).
					Style(s.Width(22), s.Height(22)).
					OnClick(func() {
						a.DeleteEntry(entryID)
						a.FocusSearch()
					})
			} else {
				ui.Box().Style(s.Width(22), s.Height(22), s.NoShrink(true))
			}
		})

		// Primary clickable card body: single-click pastes immediately (default) or selects + refocuses search.
		bodyBtn := ui.ButtonBase().Key("entry-"+entryID).Label(cardLabel).AccessSelected(selected).Style(
			s.Width(s.Fill), s.Padding(3, 10, 9, 10),
			s.Align(s.Stretch), s.Justify(s.Start),
			s.Background(s.Transparent),
			s.Hover(s.Background(d.HoverSurface)),
			motion.HoverOutTransition(),
		).OnClick(func() {
			a.SelectID(entryID)
			if a.Settings.ClickAction == settings.ClickActionPaste {
				if live, ok := a.Store.Get(entryID); ok {
					a.ActivateEntry(live, true)
				}
				return
			}
			// Double-click paste mode: keep focus on search so typing immediately filters!
			a.FocusSearch()
		}).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 && a.Settings.ClickAction == settings.ClickActionSelect {
				if live, ok := a.Store.Get(entryID); ok {
					a.ActivateEntry(live, true)
				}
			}
		})

		bodyBtn.Children(func() {
			a.viewCardBodyContent(d, e)
		})
	})
}

func (a *App) viewCardBodyContent(d tokens.Tokens, e clip.Entry) {
	switch e.Kind {
	case clip.KindImage:
		backdrop := d.WellBg
		if !d.Dark {
			backdrop = d.TrackBg
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Box().Style(
				s.Width(s.Fill), s.Height(112), s.Padding(6),
				s.Radius(tokens.ControlRadius), s.Background(backdrop),
				s.BorderWidth(1), s.BorderColor(d.Line1),
				s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
			).Children(func() {
				if thumb := a.EntryThumb(e); thumb != nil {
					ui.Image(thumb).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(4))
				} else {
					ui.Text(i18n.Tf("Image %dx%d", e.ImageWidth, e.ImageHeight)).Style(
						s.FontSize(tokens.MetaSize), s.TextColor(d.Text3),
					)
				}
			})
			ui.Text(i18n.Tf("%d×%d px · %s", e.ImageWidth, e.ImageHeight, clip.FormatBytes(e.ImageBytes))).Style(
				s.FontSize(11), s.TextColor(d.Text3), s.SingleLine(true),
			)
		})

	case clip.KindColor:
		col := s.Hex(e.ColorHex)
		fg := tokens.ReadableOn(col)
		rgbText := fmt.Sprintf("RGB(%d, %d, %d)", col.R, col.G, col.B)
		ui.Row().Style(
			s.Width(s.Fill), s.Height(42), s.Padding(0, 12), s.Radius(tokens.ControlRadius),
			s.Background(col), s.BorderWidth(1), s.BorderColor(d.Line2),
			s.Align(s.Center), s.Gap(10),
		).Children(func() {
			ui.Text(strings.ToUpper(e.ColorHex)).Style(
				s.Font(tokens.DefaultMonoFont), s.FontSize(14), s.FontWeight(700), s.TextColor(fg), s.SingleLine(true),
			)
			ui.Spacer()
			ui.Text(rgbText).Style(
				s.Font(tokens.DefaultMonoFont), s.FontSize(11.5), s.TextColor(fg.Alpha(0.88)), s.SingleLine(true),
			)
		})

	case clip.KindFiles:
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			limit := min(2, len(e.Files))
			for i := 0; i < limit; i++ {
				p := e.Files[i]
				norm := strings.ReplaceAll(strings.TrimRight(p, `\/`), `\`, "/")
				base := filepath.Base(norm)
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					if svg := icons.Get("file-text"); svg != nil {
						ui.Icon(svg).Style(s.FontSize(12), s.TextColor(d.Accent), s.NoShrink(true))
					}
					ui.Text(base).Style(
						s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(500),
						s.TextColor(d.Text), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
					)
				})
			}
			if len(e.Files) > 0 {
				ui.Text(e.Files[0]).TruncateStart().Style(
					s.Font(tokens.DefaultMonoFont), s.FontSize(11),
					s.TextColor(d.Text3), s.SingleLine(true),
				)
			}
		})

	default:
		// Up to 3 readable lines directly in the card; constant font weight avoids truncation jump on selection.
		displayText := strings.TrimSpace(e.Text)
		if len(displayText) > 360 {
			displayText = displayText[:360] + "…"
		}
		font := a.UIFontStack()
		if e.LineCount() > 1 || e.Kind == clip.KindLink || clip.CanFormatJSON(e.Text) {
			font = tokens.DefaultMonoFont
		}
		textCol := d.Text
		if e.Kind == clip.KindLink {
			textCol = d.Accent
		}
		ui.Text(displayText).Style(
			s.Width(s.Fill), s.Font(font),
			s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(450),
			s.TextColor(textCol), s.LineHeight(1.42), s.MaxLines(3),
		)
	}
}

func (a *App) viewDetailDrawer(d tokens.Tokens, vib bool) {
	cardBg := tokens.CardGlassBg(d, a.Settings.WindowMaterial, vib, false)

	ui.DynamicOn(func() string {
		e, ok := a.SelectedEntry()
		if !ok {
			return ""
		}
		return fmt.Sprintf("%s|%t|%s|%s|%t|%t|%d|%d",
			e.ID, e.Pinned, e.Alias, e.Hash,
			a.Editing.Get(), a.FormatJSONPreview.Get(),
			e.UpdatedAt.UnixNano(), a.ClockTick.Get())
	}, func(key string) {
		e, ok := a.SelectedEntryPeek()
		if !ok || key == "" {
			return
		}
		editing := a.Editing.Peek()
		canJSON := clip.CanFormatJSON(e.Text)
		canSingleLine := e.Kind == clip.KindText && e.LineCount() > 1
		canHTML := e.HTML != "" && e.Kind != clip.KindImage && e.Kind != clip.KindFiles

		// Detail header: Back button + semantic content title + metadata.
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(8, 12, 8, 10), s.Gap(8),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(d.Line1), s.NoShrink(true),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				components.ActionButton(d, components.ButtonGhost, "detail-back", i18n.T("Back"), "arrow-left").
					Style(s.MinHeight(26), s.Padding(2, 7)).
					OnClick(func() { a.CloseDetail() })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(entryDisplayTitle(e)).Style(
						s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(600),
						s.TextColor(d.Text), s.SingleLine(true),
					)
					meta := ""
					if e.SourceApp != "" {
						meta = i18n.Tf("Source: %s", e.SourceApp) + " · "
					}
					meta += i18n.Tf("Copied %s", i18n.Ago(e.UpdatedAt, a.Now()))
					ui.Text(meta).Style(s.FontSize(11), s.TextColor(d.Text3), s.SingleLine(true))
				})
				if !editing {
					pinLabel := i18n.T("Pin")
					if e.Pinned {
						pinLabel = i18n.T("Unpin")
					}
					pinBtn := components.IconButton(d, pinLabel, "pin").Key("preview-pin").
						Style(s.Width(26), s.Height(26)).
						OnClick(func() { a.TogglePinEntry(e.ID) })
					if e.Pinned {
						pinBtn.Style(s.Background(d.AccentSoft), s.TextColor(d.Accent))
					}
					if e.Kind != clip.KindImage && e.Kind != clip.KindFiles {
						components.IconButton(d, i18n.T("Edit"), "edit").Key("preview-edit").
							Style(s.Width(26), s.Height(26)).
							OnClick(func() { a.BeginEdit(e) })
					}
					if e.Kind == clip.KindImage && a.SaveImage != nil {
						components.IconButton(d, i18n.T("Save PNG…"), "download").Key("preview-save-img").
							Style(s.Width(26), s.Height(26)).
							OnClick(func() { a.SaveImage(e) })
					}
					if e.Kind == clip.KindLink && a.OpenURL != nil {
						components.IconButton(d, i18n.T("Open link"), "globe").Key("preview-open-link").
							Style(s.Width(26), s.Height(26)).
							OnClick(func() { a.OpenURL(strings.TrimSpace(e.Text)) })
					}
					delBtn := components.DangerIconButton(d, i18n.T("Delete"), "trash").Key("preview-delete").
						Style(s.Width(26), s.Height(26)).
						OnClick(func() { a.DeleteEntry(e.ID) })
					if e.Pinned {
						delBtn.Tooltip(i18n.T("Unpin this item before deleting"))
					}
				}
			})

			// Compact detail action toolbar.
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				if editing {
					components.ActionButton(d, components.ButtonPrimary, "preview-edit-save", i18n.T("Save"), "check").
						Tooltip(i18n.T("Save") + " (Ctrl+Enter)").
						OnClick(func() { a.CommitEdit(e.ID) })
					components.ActionButton(d, components.ButtonSecondary, "preview-edit-cancel", i18n.T("Cancel"), "").
						Tooltip(i18n.T("Cancel") + " (Esc)").
						OnClick(func() {
							a.Editing.Set(false)
							a.FocusSearch()
						})
					return
				}

				pasteLabel := i18n.T("Paste")
				copyLabel := i18n.T("Copy")
				if e.Kind == clip.KindFiles {
					pasteLabel = i18n.T("Paste files")
					copyLabel = i18n.T("Copy paths")
				}
				components.ActionButton(d, components.ButtonPrimary, "preview-paste", pasteLabel, "check").
					Style(s.MinHeight(26), s.Padding(2, 10)).
					OnClick(func() { a.ActivateEntry(e, true) })
				components.ActionButton(d, components.ButtonSecondary, "preview-copy", copyLabel, "copy").
					Style(s.MinHeight(26), s.Padding(2, 9)).
					OnClick(func() {
						if e.Kind == clip.KindFiles {
							a.ActivateEntryWith(e, ActivatePathsAsText, false)
						} else {
							a.ActivateEntry(e, false)
						}
					})

				if canJSON {
					toggleLabel := i18n.T("Format JSON")
					if a.FormatJSONPreview.Peek() {
						toggleLabel = i18n.T("Raw JSON")
					}
					components.ActionButton(d, components.ButtonSecondary, "preview-toggle-json", toggleLabel, "braces").
						Style(s.MinHeight(26), s.Padding(2, 8)).
						OnClick(func() { a.FormatJSONPreview.Set(!a.FormatJSONPreview.Peek()) })
					components.ActionButton(d, components.ButtonSecondary, "preview-format-json", i18n.T("Copy formatted JSON"), "copy").
						Style(s.MinHeight(26), s.Padding(2, 8)).
						OnClick(func() { a.CopyFormattedJSON(e) })
				}
				if canSingleLine {
					components.ActionButton(d, components.ButtonSecondary, "preview-single-line", i18n.T("Single line"), "wrap-text").
						Style(s.MinHeight(26), s.Padding(2, 8)).
						OnClick(func() { a.ActivateEntryWith(e, ActivateSingleLine, true) })
				}
				if canHTML {
					components.ActionButton(d, components.ButtonSecondary, "preview-paste-html", i18n.T("Paste formatted"), "code").
						Style(s.MinHeight(26), s.Padding(2, 8)).
						OnClick(func() { a.ActivateEntryWith(e, ActivateFormatted, true) })
				}
			})
		})

		// Detail content / true multiline top-aligned soft-wrapping TextArea editor.
		scroll := ui.NewScrollState()
		ui.Column().TrackScroll(scroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll),
			s.Padding(12, 14, 14, 12), s.Gap(10),
		).Children(func() {
			if editing {
				ta := ui.TextAreaBase(a.EditDraft)
				ta.Lines(10, 22).AutoFocus().
					Key("preview-edit-input").
					Label(i18n.T("Edit clipboard content")).
					Style(
						s.Width(s.Fill), s.MinHeight(240), s.Padding(10, 12),
						s.Radius(tokens.RowRadius), s.Background(d.FieldBg),
						s.BorderWidth(1), s.BorderColor(d.Accent),
						s.Font(tokens.DefaultMonoFont), s.FontSize(tokens.Scaled(tokens.BodySize)),
						s.TextColor(d.Text), s.LineHeight(1.5),
					)
				return
			}

			switch e.Kind {
			case clip.KindColor:
				a.viewColorPreview(d, e)
			case clip.KindImage:
				a.viewImagePreview(d, e)
			case clip.KindFiles:
				a.viewFilesPreview(d, cardBg, e)
			default:
				text := e.Text
				if canJSON && a.FormatJSONPreview.Peek() {
					if pretty, ok := clip.FormatJSON(e.Text); ok {
						text = pretty
					}
				}
				truncated := false
				if len(text) > previewTextDisplayLimit {
					text = text[:previewTextDisplayLimit] + "\n…"
					truncated = true
				}
				font := a.UIFontStack()
				if e.LineCount() > 1 || e.Kind == clip.KindLink || canJSON {
					font = tokens.DefaultMonoFont
				}
				ui.Box().Style(
					s.Width(s.Fill), s.Padding(12), s.Radius(tokens.RowRadius),
					s.Background(cardBg), s.BorderWidth(1), s.BorderColor(d.Line2),
				).Children(func() {
					ui.Text(text).Selectable().Style(
						s.Width(s.Fill), s.Font(font),
						s.FontSize(tokens.Scaled(tokens.BodySize)),
						s.TextColor(d.Text), s.LineHeight(1.52),
					)
				})
				if truncated {
					components.Notice(d, i18n.Tf("Showing first 32 KB — paste or copy keeps full content (%d chars).", e.CharCount()), false)
				}
			}
		})

		// Searchable alias bar available for ANY entry (no longer hidden behind pin-only!).
		if !editing {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(d.Line1), s.NoShrink(true),
			).Children(func() {
				if svg := icons.Get("pin"); svg != nil {
					ui.Icon(svg).Style(s.FontSize(tokens.IconXs), s.TextColor(d.Accent), s.NoShrink(true))
				}
				aliasInp := ui.TextInputBase(a.AliasDraft)
				aliasInp.Placeholder(i18n.T("e.g. prod-ssh, invoice…"))
				aliasInp.OnSubmit(func() {
					a.SaveAlias(e.ID, a.AliasDraft.Peek())
					a.FocusSearch()
				})
				aliasInp.Ref(&a.aliasInput).
					Key("preview-alias-input").
					Label(i18n.T("Alias (for quick search)")).
					Style(
						s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0, 8),
						s.Radius(tokens.ChipRadius), s.Background(d.FieldBg),
						s.BorderWidth(1), s.BorderColor(d.Line2), s.Focused(s.BorderColor(d.Accent)),
						s.FontSize(tokens.Scaled(tokens.MetaSize)), s.TextColor(d.Text),
					)
				components.ActionButton(d, components.ButtonSecondary, "preview-save-alias", i18n.T("Save alias"), "check").
					Style(s.MinHeight(28), s.Padding(2, 9)).
					OnClick(func() {
						a.SaveAlias(e.ID, a.AliasDraft.Peek())
						a.FocusSearch()
					})
			})
		}
	})
}

func (a *App) viewColorPreview(d tokens.Tokens, e clip.Entry) {
	col := s.Hex(e.ColorHex)
	fg := tokens.ReadableOn(col)
	rgbText := fmt.Sprintf("rgb(%d, %d, %d)", col.R, col.G, col.B)
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(150), s.Radius(tokens.CardRadius),
			s.Background(col), s.BorderWidth(1), s.BorderColor(d.Line2),
			s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		).Children(func() {
			ui.Text(strings.ToUpper(e.ColorHex)).Style(
				s.Font(tokens.DefaultMonoFont), s.FontSize(22), s.FontWeight(700), s.TextColor(fg),
			)
			ui.Text(strings.ToUpper(rgbText)).Style(
				s.Font(tokens.DefaultMonoFont), s.FontSize(tokens.MetaSize), s.TextColor(fg.Alpha(0.85)),
			)
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			components.ActionButton(d, components.ButtonSecondary, "preview-copy-rgb", i18n.T("Copy RGB"), "copy").
				OnClick(func() { a.CopyRawText(rgbText, "") })
		})
	})
}

func (a *App) viewImagePreview(d tokens.Tokens, e clip.Entry) {
	bmp := a.EntryBitmap(e)
	backdrop := d.WellBg
	if !d.Dark {
		backdrop = d.TrackBg
	}
	ui.Box().Style(
		s.Width(s.Fill), s.MinHeight(210), s.Padding(12),
		s.Radius(tokens.RowRadius), s.Background(backdrop),
		s.BorderWidth(1), s.BorderColor(d.Line2),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
	).Children(func() {
		if bmp != nil {
			ui.Image(bmp).Fit(ui.Contain).Style(
				s.Width(s.Fill), s.Height(200), s.Radius(tokens.ControlRadius),
			)
		} else {
			ui.Text(i18n.Tf("Image %dx%d", e.ImageWidth, e.ImageHeight)).Style(
				s.FontSize(tokens.BodySize), s.TextColor(d.Text3),
			)
		}
	})
}

func (a *App) viewFilesPreview(d tokens.Tokens, cardBg s.Color, e clip.Entry) {
	ui.Column().Style(
		s.Width(s.Fill), s.Radius(tokens.RowRadius), s.Overflow(s.Clip),
		s.Background(cardBg), s.BorderWidth(1), s.BorderColor(d.Line2),
	).Children(func() {
		for i, rawPath := range e.Files {
			p := rawPath
			if i > 0 {
				components.InsetDivider(d)
			}
			norm := strings.ReplaceAll(strings.TrimRight(p, `\/`), `\`, "/")
			base := filepath.Base(norm)
			missing := false
			if !a.Demo {
				if _, err := os.Stat(p); err != nil {
					missing = true
				}
			}
			textCol := d.Text
			if missing {
				textCol = d.Text4
			}
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center),
			).Children(func() {
				if svg := icons.Get("file-text"); svg != nil {
					col := d.Accent
					if missing {
						col = d.Text4
					}
					ui.Icon(svg).Style(s.FontSize(tokens.IconSm), s.TextColor(col), s.NoShrink(true))
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(base).Style(
							s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(500),
							s.TextColor(textCol), s.SingleLine(true),
						)
						if missing {
							components.Badge(i18n.T("Missing"), d.Warning, d.WarningSoft)
						}
					})
					ui.Text(p).TruncateStart().TooltipTruncated().Style(
						s.Font(tokens.DefaultMonoFont), s.FontSize(11),
						s.TextColor(d.Text3), s.SingleLine(true),
					)
				})
				components.IconButton(d, i18n.T("Copy path"), "copy").
					OnClick(func() { a.CopyRawText(p, "") })
				if a.RevealFile != nil && !missing {
					components.IconButton(d, i18n.T("Show in folder"), "folder").
						OnClick(func() { a.RevealFile(p) })
				}
			})
		}
	})
}

func (a *App) viewConfirmClearModal(d tokens.Tokens, openSig *ui.Signal[bool]) {
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(d.ModalBackdrop), motion.BackdropTransition())
		panel.Key("clip-confirm-clear").Style(
			s.Width(380), s.MaxWidth(s.Percent(92)), s.Padding(18), s.Gap(14),
			s.Radius(tokens.DialogRadius), s.Background(tokens.ModalGlassBg(d)),
			s.BorderWidth(1), s.BorderColor(d.Line2),
			s.Shadow(s.BoxShadow{X: 0, Y: 16, Blur: 40, Spread: -8, Color: s.RGBA(0, 0, 0, 0.44)}),
			motion.ModalTransition(),
		)
		panel.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(i18n.T("Clear all unpinned items?")).Style(
					s.FontSize(tokens.SectionSize), s.FontWeight(600), s.TextColor(d.Text),
				)
				ui.Text(func() string {
					st := a.Stats.Get()
					return i18n.Tf("This removes %d unpinned items and cached images. Pinned snippets stay untouched.", max(0, st.Total-st.Pinned))
				}).Style(
					s.FontSize(tokens.Scaled(tokens.BodySize)), s.TextColor(d.Text3), s.LineHeight(1.45),
				)
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				components.ActionButton(d, components.ButtonSecondary, "confirm-clear-cancel", i18n.T("Cancel"), "").
					OnClick(func() { openSig.Set(false) })
				components.ActionButton(d, components.ButtonDangerSolid, "confirm-clear-ok", i18n.T("Clear unpinned items"), "trash").
					OnClick(func() { a.ClearUnpinned() })
			})
		})
	})
}

func (a *App) viewFooter(d tokens.Tokens) {
	ui.Row().Key("clip-footer").Style(
		s.Width(s.Fill), s.Height(28), s.Padding(0, 12),
		s.Gap(8), s.Align(s.Center), s.NoShrink(true),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(d.Line1),
	).Children(func() {
		ui.Text(func() string {
			if a.UndoAvailable.Get() {
				return i18n.T("Ctrl+Z to undo last delete")
			}
			if a.KeepOpen.Get() {
				return i18n.T("Window locked · Stays open after paste")
			}
			if a.ClickActionSig.Get() == settings.ClickActionSelect {
				return i18n.T("Double-click or Enter to paste · Space")
			}
			return i18n.T("Click to paste · Space preview · Alt+1–9")
		}).Style(
			s.FontSize(11), s.TextColor(d.Text4), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
		)
		ui.Text(func() string {
			shown := len(a.Items.Get())
			total := a.TotalCount.Get()
			if a.Query.Get() != "" || a.Filter.Get() != clip.FilterAll {
				return i18n.Tf("Showing %d / %d", shown, total)
			}
			return i18n.Tf("%d items", total)
		}).Style(
			s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(d.Text3), s.SingleLine(true), s.NoShrink(true),
		)
	})
}
