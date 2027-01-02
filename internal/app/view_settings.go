package app

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/11ximi/lite-ui/appearanceui"
	"github.com/11ximi/lite-ui/components"
	"github.com/11ximi/lite-ui/icons"
	"github.com/11ximi/lite-ui/languageui"
	"github.com/11ximi/lite-ui/motion"
	"github.com/11ximi/lite-ui/settingsui"
	"github.com/11ximi/lite-ui/startupui"
	"github.com/11ximi/lite-ui/tokens"
	"github.com/11ximi/lite-ui/updateui"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
)

// SettingsView mounts Lite Clip's dedicated standalone native Settings window.
// It is completely decoupled from the floating clipboard panel: standard window
// chrome (TitleBarHidden + native caption buttons), resizable, spacious grouped
// cards, zero-rebuild smooth material/opacity controls, and a top-layer toast.
func (a *App) SettingsView() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.SettingsConfirmClear.Peek() {
			a.SettingsConfirmClear.Set(false)
			return
		}
		if strings.TrimSpace(a.SettingsQuery.Peek()) != "" {
			a.SettingsQuery.Set("")
			return
		}
		if a.SettingsFocus.Peek() != "" {
			a.SettingsFocus.Set("")
			return
		}
		a.CloseSettings()
	})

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
			return tokens.ShellChromeWith(d, a.MaterialModeSig.Get(), a.MaterialOpacitySig.Get(), k.vib, false)
		}
		c.Root().Style(s.Background(func() s.Color {
			if k.vib || a.MaterialModeSig.Get() == tokens.MaterialTransparent {
				return s.Transparent
			}
			return shellBg()
		}))

		root := ui.Row().Key("settings-window-root").Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch),
			s.Background(shellBg), s.Overflow(s.Clip),
		)
		root.Children(func() {
			a.viewSettingsSidebar(d)

			// Right pane extends to the top so there is no separate titlebar band;
			// the drag strip reserves room for the native caption buttons.
			ui.Column().Key("settings-main").Style(
				s.Grow(1), s.MinWidth(0), s.Height(s.Fill),
				s.Background(func() s.Color {
					return tokens.WorkspacePaneBgWith(d, a.MaterialModeSig.Get(), k.vib, false)
				}),
			).Children(func() {
				a.viewSettingsDragBar()

				scroll := ui.NewScrollState()
				ui.Column().Key("settings-content-scroll").TrackScroll(scroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
					s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Scroll),
					s.Padding(10, 24, 28, 22), s.Gap(16),
				).Children(func() {
					ui.Show(func() bool { return a.SettingsFocus.Get() != "" }, func() {
						a.viewSettingsFocusNotice(d)
					}, nil)
					type contentKey struct{ tab, query string }
					ui.DynamicOn(func() contentKey {
						return contentKey{tab: a.SettingsTab.Get(), query: a.SettingsQuery.Get()}
					}, func(ck contentKey) {
						if strings.TrimSpace(ck.query) != "" {
							settingsui.Results(settingsui.ResultsConfig{
								Tokens:    d,
								Lang:      i18n.Language(),
								Query:     ck.query,
								Entries:   clipSettingsSearchEntries(),
								PageTitle: clipSettingsPageTitle,
								OnOpen: func(e settingsui.Entry) {
									a.SettingsQuery.Set("")
									a.SettingsFocus.Set(e.Key)
									a.SettingsTab.Set(e.Page)
								},
								OnClear: func() { a.SettingsQuery.Set("") },
							})
							return
						}
						switch ck.tab {
						case "appearance":
							a.viewSettingsAppearance(d)
						case "privacy":
							a.viewSettingsPrivacy(d)
						case "updates":
							a.viewSettingsUpdates(d)
						case "general":
							a.viewSettingsGeneral(d)
						default:
							a.viewSettingsInput(d)
						}
					})
				})
			})
		})

		// Top-layer toast rendered INSIDE Settings window so it is NEVER buried behind a modal.
		ui.Show(func() bool { return a.SettingsToast.Get() != "" }, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Bottom(18), s.Right(22), s.MaxWidth(420),
			).Children(func() {
				ui.Dynamic(func() {
					if msg := a.SettingsToast.Get(); msg != "" {
						components.Notice(d, msg, a.SettingsToastErr.Get())
					}
				})
			})
		})

		a.viewConfirmClearModal(d, a.SettingsConfirmClear)
	})
}

// viewSettingsTitleBar renders the brand header inside the sidebar, aligned
// with the native titlebar height and respecting macOS traffic-light insets.
func (a *App) viewSettingsTitleBar(d tokens.Tokens) {
	c := ui.Current()
	bar := c.TitleBar()
	layout := func() components.TitleBarMetrics {
		return components.TitleBarLayout(c.Size().Get().Width, bar.Get())
	}

	ui.Row().Key("settings-titlebar").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8),
		s.Height(func() s.Length { return s.Px(max(float32(38), layout().Height)) }),
		s.Padding(func() s.Edges {
			l := layout()
			return s.Pad(0, 4, 0, max(float32(4), l.LeftPadding))
		}),
	).DragWindow().Children(func() {
		if src := BrandIcon(); src != nil {
			ui.Image(func() ui.ImageSource { return src }).Style(
				s.Width(18), s.Height(18), s.Radius(4), s.Overflow(s.Clip), s.NoShrink(true),
			)
		} else if svg := icons.Get("clipboard"); svg != nil {
			ui.Icon(svg).Style(s.FontSize(tokens.IconMd), s.TextColor(d.Accent), s.NoShrink(true))
		}
		ui.Text(i18n.T("Lite Clip Settings")).Style(
			s.FontSize(tokens.BodySize), s.FontWeight(600), s.TextColor(d.Text), s.SingleLine(true),
		)
	})
}

// viewSettingsDragBar reserves the native caption area at the top of the
// content pane and makes the rest of that strip draggable.
func (a *App) viewSettingsDragBar() {
	c := ui.Current()
	bar := c.TitleBar()
	layout := func() components.TitleBarMetrics {
		return components.TitleBarLayout(c.Size().Get().Width, bar.Get())
	}
	ui.Row().Key("settings-content-titlebar").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center),
		s.Height(func() s.Length { return s.Px(max(float32(38), layout().Height)) }),
		s.Padding(func() s.Edges {
			l := layout()
			return s.Pad(0, l.RightPadding+10, 0, 0)
		}),
	).Children(func() {
		ui.Box().Key("settings-content-drag").Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
	})
}

func (a *App) viewSettingsSidebar(d tokens.Tokens) {
	ui.Column().Key("settings-sidebar").Style(
		s.Width(196), s.NoShrink(true), s.Height(s.Fill),
		s.Padding(0, 10, 12, 10), s.Gap(4),
		s.Background(tokens.ModalSidebarBg(d)),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(d.Line1),
	).Children(func() {
		a.viewSettingsTitleBar(d)
		ui.SearchField(a.SettingsQuery).Key("settings-search").
			Label(i18n.T("Search settings")).
			Placeholder(i18n.T("Search settings…")).
			Style(s.Width(s.Fill), s.NoShrink(true), s.FontSize(tokens.Scaled(tokens.MetaSize)))

		group := func(title string, tabs []struct{ id, icon, label string }) {
			ui.Text(title).Style(
				s.FontSize(11), s.FontWeight(600), s.TextColor(d.Text3),
				s.Padding(10, 10, 3, 10), s.SingleLine(true),
			)
			for _, tab := range tabs {
				tb := tab
				active := func() bool {
					return a.SettingsTab.Get() == tb.id && strings.TrimSpace(a.SettingsQuery.Get()) == ""
				}
				// Left-aligned nav items (Justify Start) with clear Accent selected state vs subtle neutral hover.
				btn := ui.ButtonBase().Key("settings-tab-"+tb.id).Label(tb.label).AccessSelected(active).Style(
					s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Gap(9),
					s.Radius(tokens.ControlRadius), s.Align(s.Center), s.Justify(s.Start),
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
						return d.Text2
					}),
					s.Hover(s.Background(d.HoverSidebar), s.TextColor(d.Text)),
					motion.HoverOutTransition(),
				).OnClick(func() {
					a.SettingsQuery.Set("")
					a.SettingsFocus.Set("")
					a.SettingsTab.Set(tb.id)
				})
				btn.Children(func() {
					if svg := icons.Get(tb.icon); svg != nil {
						ui.Icon(svg).Style(s.FontSize(tokens.IconSm), s.NoShrink(true))
					}
					ui.Text(tb.label).Style(
						s.FontSize(tokens.Scaled(tokens.BodySize)), s.SingleLine(true),
						s.FontWeight(func() s.Weight {
							if active() {
								return 600
							}
							return 500
						}),
					)
				})
			}
		}
		group(i18n.T("Usage"), []struct{ id, icon, label string }{
			{"input", "clipboard", i18n.T("Summon & paste")},
			{"privacy", "shield", i18n.T("History & privacy")},
		})
		group(i18n.T("App settings"), []struct{ id, icon, label string }{
			{"general", "sliders", i18n.T("General")},
			{"appearance", "palette", i18n.T("Appearance")},
			{"updates", "download", i18n.T("About & updates")},
		})

		ui.Spacer()

		// Subtle bottom version & local data shortcut.
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 2, 8), s.Gap(6)).Children(func() {
			if a.OpenDataDir != nil {
				btn := ui.ButtonBase().Key("settings-open-datadir").Label(i18n.T("Open folder")).Style(
					s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(6),
					s.Radius(tokens.ControlRadius), s.Align(s.Center), s.Justify(s.Start),
					s.Background(s.Transparent), s.TextColor(d.Text3),
					s.Hover(s.Background(d.HoverSidebar), s.TextColor(d.Text)),
					motion.HoverOutTransition(),
				).OnClick(func() { a.OpenDataDir() })
				btn.Children(func() {
					if svg := icons.Get("folder"); svg != nil {
						ui.Icon(svg).Style(s.FontSize(tokens.IconXs), s.NoShrink(true))
					}
					ui.Text(i18n.T("Data folder")).Style(s.FontSize(11.5), s.SingleLine(true))
				})
			}
			ui.Text("Lite Clip v"+Version).Style(
				s.Font(tokens.DefaultMonoFont), s.FontSize(10.5), s.TextColor(d.Text4),
				s.Padding(0, 8), s.SingleLine(true),
			)
		})
	})
}

func settingsSection(d tokens.Tokens, heading string, content func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7), s.NoShrink(true)).Children(func() {
		ui.Text(heading).Style(
			s.FontSize(tokens.Scaled(tokens.MetaSize)), s.FontWeight(600),
			s.TextColor(d.Text3), s.Padding(0, 4), s.SingleLine(true),
		)
		ui.Column().Style(
			s.Width(s.Fill), s.Radius(tokens.CardRadius), s.Overflow(s.Clip),
			s.Background(d.Surface), s.BorderWidth(1), s.BorderColor(d.Line2), s.NoShrink(true),
		).Children(content)
	})
}

func (a *App) viewSettingsInput(d tokens.Tokens) {

	// Section 1: Summon & window placement.
	settingsSection(d, i18n.T("Summon & window"), func() {
		// Native MyGo ShortcutRecorder (custom shortcut recording + reset to Alt+V).
		initKS, _ := ui.ParseKeyShortcut(a.Settings.Hotkey)
		if initKS.IsZero() {
			initKS, _ = ui.ParseKeyShortcut(settings.DefaultHotkey)
		}
		hkSig := ui.NewSignal(initKS)

		applyShortcut := func(acc string) {
			if a.ApplyHotkey != nil {
				if err := a.ApplyHotkey(acc); err != nil {
					if cur, perr := ui.ParseKeyShortcut(a.Settings.Hotkey); perr == nil {
						hkSig.Set(cur)
					}
					a.HotkeyError.Set(i18n.Tf("Global hotkey %s is already in use — change it in Settings.", acc))
					a.ShowSettingsToast(i18n.Tf("Shortcut %s is already in use", acc), true)
					if a.OnTraySync != nil {
						a.OnTraySync()
					}
					return
				}
			}
			a.HotkeyError.Set("")
			a.Settings.Hotkey = acc
			a.SaveSettingsOnly()
			a.ShowSettingsToast(i18n.Tf("Global shortcut set to %s", acc), false)
			if a.OnTraySync != nil {
				a.OnTraySync()
			}
		}

		components.SettingRow(d, i18n.T("Global hotkey"), i18n.T("Click the recorder to set any shortcut (avoids hijacking Win+V)."), func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				rec := ui.ShortcutRecorder(hkSig)
				rec.Placeholder(i18n.T("Record shortcut…")).
					Label(i18n.T("Global hotkey")).
					Validate(func(ks ui.KeyShortcut) error {
						if ks.IsZero() {
							return nil
						}
						acc := ks.Accelerator()
						low := strings.ToLower(acc)
						if low == "super+v" || low == "win+v" || low == "meta+v" {
							return errors.New(i18n.T("Win+V is reserved by Windows — choose another shortcut."))
						}
						if !settings.IsValidHotkey(acc) {
							return errors.New(i18n.T("Press a modifier + key or F1–F12."))
						}
						return nil
					})
				rec.Key("settings-hotkey").
					Style(s.MinWidth(148), s.MinHeight(tokens.ControlHeight)).
					OnChange(func() {
						ks := hkSig.Peek()
						if ks.IsZero() {
							// Clearing reverts to default Alt+V so user never loses global summon.
							if def, err := ui.ParseKeyShortcut(settings.DefaultHotkey); err == nil {
								hkSig.Set(def)
							}
							applyShortcut(settings.DefaultHotkey)
							return
						}
						applyShortcut(ks.Accelerator())
					})

				components.ActionButton(d, components.ButtonSecondary, "settings-hotkey-reset", i18n.T("Reset"), "refresh").
					OnClick(func() {
						if def, err := ui.ParseKeyShortcut(settings.DefaultHotkey); err == nil {
							hkSig.Set(def)
						}
						applyShortcut(settings.DefaultHotkey)
					})
			})
		})
		ui.Show(func() bool { return a.HotkeyError.Get() != "" }, func() {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 14, 10, 14)).Children(func() {
				ui.Dynamic(func() {
					if msg := a.HotkeyError.Get(); msg != "" {
						components.Notice(d, msg, true)
					}
				})
			})
		})

		components.InsetDivider(d)

		// Popup placement selector (Near cursor / Screen center / Last position).
		posModes := []string{settings.PopupCursor, settings.PopupCenter, settings.PopupLast}
		posLabels := []string{i18n.T("Near cursor"), i18n.T("Screen center"), i18n.T("Last position")}
		posIdx := 0
		for i, m := range posModes {
			if m == a.Settings.PopupPosition {
				posIdx = i
			}
		}
		posSig := ui.NewSignal(posIdx)
		components.SettingRow(d, i18n.T("Popup position"), i18n.T("Where the clipboard panel appears when summoned."), func() {
			ui.Segmented(posSig, posLabels...).Key("settings-popup-pos").Label(i18n.T("Popup position")).
				Style(s.FontSize(tokens.Scaled(tokens.MetaSize)), s.NoShrink(true)).
				OnChange(func() {
					idx := posSig.Peek()
					if idx >= 0 && idx < len(posModes) {
						a.Settings.PopupPosition = posModes[idx]
						a.SaveSettingsOnly()
					}
				})
		})
	})

	// Section 2: Paste & interaction behavior.
	settingsSection(d, i18n.T("Paste & interaction"), func() {
		clickIdx := 0
		if a.Settings.ClickAction == settings.ClickActionSelect {
			clickIdx = 1
		}
		clickSig := ui.NewSignal(clickIdx)
		components.SettingRow(d, i18n.T("Click item action"), i18n.T("Choose whether a single click pastes immediately or selects first."), func() {
			ui.Segmented(clickSig, i18n.T("Single-click paste"), i18n.T("Double-click paste")).
				Key("settings-click-action").Label(i18n.T("Click item action")).
				Style(s.FontSize(tokens.Scaled(tokens.MetaSize)), s.NoShrink(true)).
				OnChange(func() {
					if clickSig.Peek() == 1 {
						a.Settings.ClickAction = settings.ClickActionSelect
					} else {
						a.Settings.ClickAction = settings.ClickActionPaste
					}
					a.SaveSettingsOnly()
				})
		})
		components.InsetDivider(d)

		autoPasteSig := ui.NewSignal(a.Settings.AutoPaste)
		components.SettingRow(d, i18n.T("Auto-paste"), i18n.T("Hides the panel, restores focus, and pastes automatically."), func() {
			ui.Switch(autoPasteSig, "").Key("settings-autopaste").Label(i18n.T("Auto-paste")).
				Style(s.NoShrink(true)).
				OnChange(func() {
					a.Settings.AutoPaste = autoPasteSig.Peek()
					a.SaveSettingsOnly()
				})
		})
		components.InsetDivider(d)

		blurSig := ui.NewSignal(a.Settings.HideOnBlur)
		components.SettingRow(d, i18n.T("Hide when focus is lost"), i18n.T("Closes the panel automatically when you click outside."), func() {
			ui.Switch(blurSig, "").Key("settings-hide-blur").Label(i18n.T("Hide when focus is lost")).
				Style(s.NoShrink(true)).
				OnChange(func() {
					a.Settings.HideOnBlur = blurSig.Peek()
					a.SaveSettingsOnly()
				})
		})
	})

}

func (a *App) viewSettingsGeneral(d tokens.Tokens) {
	lang := i18n.Language()
	settingsSection(d, i18n.T("Language & startup"), func() {
		languageui.Row(languageui.Config{
			Tokens:        d,
			Lang:          lang,
			IncludeSystem: true,
			Current:       func() string { return a.Settings.Language },
			Watch:         func() uint64 { return a.SettingsRev.Get() },
			OnChange: func(code string) {
				a.Settings.Language = code
				var pref []string
				if a.SystemLocale != "" {
					pref = []string{a.SystemLocale}
				}
				i18n.SetLanguage(i18n.Resolve(code, pref))
				a.SaveSettingsAndRefreshVisuals()
				if a.OnTraySync != nil {
					a.OnTraySync()
				}
			},
		})
		components.InsetDivider(d)
		startupui.Rows(startupui.Config{
			Tokens:  d,
			Lang:    lang,
			Enabled: func() bool { return a.Settings.LaunchAtStartup },
			Silent:  func() bool { return a.Settings.StartMinimized },
			Watch:   func() uint64 { return a.SettingsRev.Get() },
			OnChange: func(enabled, silent bool) error {
				if a.ApplyStartup != nil {
					if err := a.ApplyStartup(enabled, silent); err != nil {
						return err
					}
				}
				a.Settings.LaunchAtStartup = enabled
				a.Settings.StartMinimized = enabled && silent
				a.SaveSettingsOnly()
				return nil
			},
			OnError: func(err error) {
				a.ShowSettingsToast(i18n.Tf("Couldn't update startup setting: %s", err), true)
			},
		})
	})
}

func (a *App) viewSettingsAppearance(d tokens.Tokens) {
	lang := i18n.Language()
	fontChoices := a.CuratedFonts()

	// Section 1: Theme, accent, and typography.
	settingsSection(d, i18n.T("Theme & typography"), func() {
		appearanceui.ThemeModeRow(appearanceui.ThemeModeConfig{
			Tokens:  d,
			Lang:    lang,
			Current: func() string { return a.Settings.Theme },
			Watch:   func() uint64 { return a.SettingsRev.Get() },
			OnChange: func(mode string) {
				a.Settings.Theme = mode
				if a.ApplyTheme != nil {
					a.ApplyTheme(mode)
				}
				a.SaveSettingsAndRefreshVisuals()
			},
		})
		components.InsetDivider(d)
		appearanceui.AccentPicker(appearanceui.AccentConfig{
			Tokens: d,
			Lang:   lang,
			Current: func() string {
				if a.Settings.AccentColor == "" {
					return "#5e8bff"
				}
				return a.Settings.AccentColor
			},
			Watch: func() uint64 { return a.SettingsRev.Get() },
			OnApply: func(hex string) {
				if strings.EqualFold(hex, "#5e8bff") {
					hex = ""
				}
				a.Settings.AccentColor = hex
				a.SaveSettingsAndRefreshVisuals()
			},
		})
		components.InsetDivider(d)
		appearanceui.FontPicker(appearanceui.FontConfig{
			Tokens:  d,
			Lang:    lang,
			Current: func() string { return a.Settings.FontFamily },
			Choices: fontChoices,
			Watch:   func() uint64 { return a.SettingsRev.Get() },
			OnApply: func(f string) {
				a.Settings.FontFamily = f
				a.SaveSettingsAndRefreshVisuals()
			},
		})
	})

	// Section 2: Window material & smooth continuous opacity slider (ZERO tree rebuilds!).
	settingsSection(d, i18n.T("Window material"), func() {
		modes := []string{tokens.MaterialGlass, tokens.MaterialTransparent, tokens.MaterialOpaque}
		labels := []string{i18n.T("Glass"), i18n.T("Transparent"), i18n.T("Opaque")}
		modeIndex := func() int {
			cur := a.MaterialModeSig.Peek()
			for i, m := range modes {
				if m == cur {
					return i
				}
			}
			return 0
		}
		modeSig := ui.NewSignal(modeIndex())
		ui.Watch(func() string { return a.MaterialModeSig.Get() }, func(string, string) {
			if idx := modeIndex(); modeSig.Peek() != idx {
				modeSig.Set(idx)
			}
		})

		components.SettingRow(d, i18n.T("Window shell style"), i18n.T("Choose glass vibrancy, transparent tint, or solid opaque."), func() {
			ui.Segmented(modeSig, labels...).Key("window-material").Label(i18n.T("Window shell style")).
				Style(s.FontSize(tokens.Scaled(tokens.BodySize)), s.NoShrink(true)).
				OnChange(func() {
					idx := modeSig.Peek()
					if idx >= 0 && idx < len(modes) {
						a.SetWindowMaterial(modes[idx])
					}
				})
		})

		components.InsetDivider(d)

		disabled := func() bool { return a.MaterialModeSig.Get() == tokens.MaterialOpaque }
		components.SettingRow(d, i18n.T("Material opacity"), i18n.T("Drag smoothly to balance glass translucency and text clarity."), func() {
			ui.Row().Style(s.Width(230), s.Gap(10), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				// Use continuous ui.Slider (zero barcode tick marks!) bound directly to MaterialOpacitySig.
				ui.Slider(a.MaterialOpacitySig, tokens.MaterialMinOpacity, tokens.MaterialMaxOpacity).
					Key("material-opacity").Label(i18n.T("Material opacity")).
					Disabled(disabled).AccessDisabled(disabled).
					Style(s.Grow(1), s.MinWidth(0)).
					OnChange(func() {
						a.SetMaterialOpacity(a.MaterialOpacitySig.Peek())
					})
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(math.Round(a.MaterialOpacitySig.Get()*100)))
				}).Style(
					s.Width(38), s.FontSize(tokens.Scaled(tokens.MetaSize)), s.FontFeatures("tnum"),
					s.SingleLine(true), s.NoShrink(true),
					s.TextColor(func() s.Color {
						if disabled() {
							return d.Text4
						}
						return d.Text2
					}),
				)
			})
		})
	})
}

func (a *App) viewSettingsPrivacy(d tokens.Tokens) {
	// Section 1: History & retention.
	settingsSection(d, i18n.T("History & retention"), func() {
		components.SettingRow(d, i18n.T("Storage summary"), "", func() {
			ui.Text(func() string {
				st := a.Stats.Get()
				return i18n.Tf("%d total · %d pinned · %d images (%s)",
					st.Total, st.Pinned, st.Images, clip.FormatBytes(st.ImageBytes))
			}).Style(s.FontSize(tokens.Scaled(tokens.MetaSize)), s.FontFeatures("tnum"), s.TextColor(d.Text2))
		})
		components.InsetDivider(d)

		limitLabels := make([]string, len(settings.MaxItemPresets))
		limitIdx := 2
		for i, n := range settings.MaxItemPresets {
			limitLabels[i] = i18n.Tf("%d items limit", n)
			if n == a.Settings.MaxItems {
				limitIdx = i
			}
		}
		limitSig := ui.NewSignal(limitIdx)
		components.SettingRow(d, i18n.T("History limit"), i18n.T("Older unpinned items are trimmed automatically; pinned items stay forever."), func() {
			ui.Segmented(limitSig, limitLabels...).Key("settings-limit").Label(i18n.T("History limit")).
				Style(s.FontSize(tokens.Scaled(tokens.MetaSize)), s.NoShrink(true)).
				OnChange(func() {
					idx := limitSig.Peek()
					if idx >= 0 && idx < len(settings.MaxItemPresets) {
						a.Settings.MaxItems = settings.MaxItemPresets[idx]
						_ = a.Store.SetMaxItems(a.Settings.MaxItems)
						a.RefreshItems()
						a.SaveSettingsOnly()
						if a.OnTraySync != nil {
							a.OnTraySync()
						}
					}
				})
		})
		components.InsetDivider(d)

		ttlLabels := make([]string, len(settings.RetentionDayPresets))
		ttlIdx := 1
		for i, days := range settings.RetentionDayPresets {
			if days == 0 {
				ttlLabels[i] = i18n.T("Never")
			} else {
				ttlLabels[i] = i18n.Tf("%d days", days)
			}
			if days == a.Settings.RetentionDays {
				ttlIdx = i
			}
		}
		ttlSig := ui.NewSignal(ttlIdx)
		components.SettingRow(d, i18n.T("Auto-expire unpinned"), i18n.T("Automatically removes unpinned items older than this period."), func() {
			ui.Segmented(ttlSig, ttlLabels...).Key("settings-ttl").Label(i18n.T("Auto-expire unpinned")).
				Style(s.FontSize(tokens.Scaled(tokens.MetaSize)), s.NoShrink(true)).
				OnChange(func() {
					idx := ttlSig.Peek()
					if idx >= 0 && idx < len(settings.RetentionDayPresets) {
						a.Settings.RetentionDays = settings.RetentionDayPresets[idx]
						_ = a.Store.SetRetentionDays(a.Settings.RetentionDays)
						a.RefreshItems()
						a.SaveSettingsOnly()
						if a.OnTraySync != nil {
							a.OnTraySync()
						}
					}
				})
		})
	})

	// Section 2: Privacy protection (with true scrollable multiline TextAreaBase).
	settingsSection(d, i18n.T("Privacy protection"), func() {
		secretSig := ui.NewSignal(a.Settings.IgnoreSecrets)
		components.SettingRow(d, i18n.T("Ignore sensitive tokens"), i18n.T("Skips text looking like API keys or private key blocks (e.g. sk-…, PEM)."), func() {
			ui.Switch(secretSig, "").Key("settings-ignore-secrets").Label(i18n.T("Ignore sensitive tokens")).
				Style(s.NoShrink(true)).
				OnChange(func() {
					a.Settings.IgnoreSecrets = secretSig.Peek()
					a.SaveSettingsOnly()
				})
		})
		components.InsetDivider(d)

		noiseSig := ui.NewSignal(a.Settings.IgnoreSelectionNoise)
		components.SettingRow(d, i18n.T("Ignore border/separator selections"), i18n.T("Skips selections made only of border or divider characters (e.g. -----, ─────) and restores the previous clipboard item."), func() {
			ui.Switch(noiseSig, "").Key("settings-ignore-selection-noise").Label(i18n.T("Ignore border/separator selections")).
				Style(s.NoShrink(true)).
				OnChange(func() {
					a.Settings.IgnoreSelectionNoise = noiseSig.Peek()
					a.SaveSettingsOnly()
				})
		})
		components.InsetDivider(d)

		ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(2)).Children(func() {
					ui.Text(i18n.T("Ignored apps")).Style(
						s.FontSize(tokens.Scaled(tokens.BodySize)), s.FontWeight(500), s.TextColor(d.Text),
					)
					ui.Text(i18n.T("Clipboard copies from these processes are never recorded (one per line).")).Style(
						s.FontSize(tokens.Scaled(tokens.MetaSize)), s.TextColor(d.Text3), s.LineHeight(1.35),
					)
				})
				components.ActionButton(d, components.ButtonSecondary, "settings-apply-ignored", i18n.T("Apply list"), "check").
					OnClick(func() {
						a.Settings.IgnoredApps = settings.ParseIgnoredAppsText(a.IgnoredDraft.Peek())
						a.IgnoredDraft.Set(strings.Join(a.Settings.IgnoredApps, "\n"))
						a.SaveSettingsOnly()
						a.ShowSettingsToast(i18n.T("Ignored apps updated"), false)
					})
			})
			// True multiline scrollable TextArea showing all 6+ default password managers cleanly without slicing.
			ta := ui.TextAreaBase(a.IgnoredDraft)
			ta.Lines(6, 8).
				Key("settings-ignored-apps").Label(i18n.T("Ignored apps")).
				Style(
					s.Width(s.Fill), s.MinHeight(124), s.Padding(8, 10),
					s.Radius(tokens.ControlRadius), s.Background(d.FieldBg),
					s.BorderWidth(1), s.BorderColor(d.Line2), s.Focused(s.BorderColor(d.Accent)),
					s.Font(tokens.DefaultMonoFont), s.FontSize(tokens.Scaled(tokens.MetaSize)),
					s.TextColor(d.Text), s.LineHeight(1.45),
				)
		})
	})

	// Section 3: Backup & cleanup (consistent secondary buttons + destructive clear).
	settingsSection(d, i18n.T("Backup & cleanup"), func() {
		if a.ExportPinned != nil || a.ImportPinned != nil {
			components.SettingRow(d, i18n.T("Backup pinned snippets"), i18n.T("Export or import pinned text snippets as local JSON."), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if a.ExportPinned != nil {
						components.ActionButton(d, components.ButtonSecondary, "settings-export-pinned", i18n.T("Export JSON…"), "download").
							OnClick(func() { a.ExportPinned() })
					}
					if a.ImportPinned != nil {
						components.ActionButton(d, components.ButtonSecondary, "settings-import-pinned", i18n.T("Import JSON…"), "folder").
							OnClick(func() { a.ImportPinned() })
					}
				})
			})
			components.InsetDivider(d)
		}

		components.SettingRow(d, i18n.T("Clear unpinned"), i18n.T("Removes all unpinned items while keeping pinned snippets intact."), func() {
			components.ActionButton(d, components.ButtonDestructive, "settings-clear-unpinned", i18n.T("Clear now"), "trash").
				OnClick(func() { a.RequestClearUnpinnedFromSettings() })
		})
	})
}

func (a *App) viewSettingsUpdates(d tokens.Tokens) {
	lang := i18n.Language()
	settingsSection(d, i18n.T("Software updates"), func() {
		ui.Dynamic(func() {
			var progSig *ui.Signal[float64]
			var stageSig *ui.Signal[string]
			if a.Updates != nil {
				progSig = a.Updates.progressSig
				stageSig = a.Updates.stageSig
			}
			updateui.Section(updateui.Config{
				Tokens:      d,
				Lang:        lang,
				State:       a.Updates.UIState(),
				ProgressSig: progSig,
				StageSig:    stageSig,
				OnAutoCheck: func(enabled bool) error {
					a.Settings.AutoCheckUpdates = enabled
					if a.Updates != nil {
						a.Updates.SetAutoCheck(enabled)
					}
					a.SaveSettingsOnly()
					return nil
				},
				OnAutoInstall: func(enabled bool) error {
					a.Settings.AutoInstallUpdates = enabled
					if a.Updates != nil {
						a.Updates.SetAutoInstall(enabled)
					}
					a.SaveSettingsOnly()
					return nil
				},
				OnCheck: func() {
					if a.Updates != nil {
						a.Updates.CheckManual()
					}
				},
				OnDownload: func() {
					if a.Updates != nil {
						a.Updates.Download()
					}
				},
				OnInstall: func(forceNow bool) {
					if a.Updates != nil {
						a.Updates.Install(forceNow)
					}
				},
				OnOpenPage: func(url string) {
					if a.OpenURL != nil {
						a.OpenURL(url)
					}
				},
			})
		})
	})

	// Section 2: About & local data (eliminates empty bottom void and gives direct access to local data).
	settingsSection(d, i18n.T("About & local data"), func() {
		dataDesc := i18n.T("History, cached images, and settings are stored strictly on this device.")
		if a.DataDir != "" {
			dataDesc = a.DataDir
		}
		components.SettingRow(d, i18n.T("Data folder"), dataDesc, func() {
			if a.OpenDataDir != nil {
				components.ActionButton(d, components.ButtonSecondary, "settings-about-datadir", i18n.T("Open folder"), "folder").
					OnClick(func() { a.OpenDataDir() })
			}
		})
		components.InsetDivider(d)
		components.SettingRow(d, i18n.T("Project homepage"), i18n.T("Release notes & source code on GitHub."), func() {
			if a.OpenURL != nil {
				components.ActionButton(d, components.ButtonSecondary, "settings-open-github", i18n.T("Open GitHub"), "globe").
					OnClick(func() { a.OpenURL(ProjectURL) })
			}
		})
	})
}
