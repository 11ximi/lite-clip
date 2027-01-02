package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ximi/lite-kit/atomicfile"
	kitplatform "github.com/11ximi/lite-kit/platform"
	kitsetup "github.com/11ximi/lite-kit/setup"
	"github.com/11ximi/lite-ui/appkit"
	_ "github.com/11ximi/lite-ui/e2e"
	"github.com/11ximi/lite-ui/setupui"
	"github.com/11ximi/lite-ui/startupui"
	"github.com/11ximi/lite-ui/trayui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/app"
	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
	"github.com/11ximi/lite-clip/internal/settings"
	"github.com/11ximi/lite-clip/internal/winclip"
)

const (
	appDisplayName  = "Lite Clip"
	appExeName      = "LiteClip.exe"
	appIdentifier   = "io.lite-clip.desktop"
	releaseURLBase  = "https://github.com/11ximi/lite-clip/releases/tag/v"
	clipDebounceDur = 60 * time.Millisecond

	defaultPanelWidth  = 420
	defaultPanelHeight = 580
)

func setupKitConfig(ver string) kitsetup.Config {
	return kitsetup.Config{
		AppExeName:          appExeName,
		UninstallExeName:    kitsetup.DefaultUninstallExeName,
		DisplayName:         appDisplayName,
		InstallDirName:      "LiteClip",
		Identifier:          appIdentifier,
		Publisher:           appDisplayName,
		Version:             ver,
		IconFileName:        "LiteClip.ico",
		DefaultManifest:     []string{appExeName, "LiteClip.ico", "LICENSE", "README.md"},
		AutoStartSilentFlag: kitplatform.DefaultSilentFlag,
	}
}

func currentVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return app.Version
}

func localizedSetupText(key string) setupui.LocalizedText {
	return setupui.LocalizedText{
		EN: i18n.Translate(i18n.English, key),
		ZH: i18n.Translate(i18n.Chinese, key),
	}
}

func clampToWorkArea(workArea mygo.Rectangle, x, y, w, h int) (int, int) {
	minX := workArea.X + 10
	maxX := workArea.X + workArea.Width - w - 10
	if maxX < minX {
		x = minX
	} else {
		x = min(max(x, minX), maxX)
	}
	minY := workArea.Y + 10
	maxY := workArea.Y + workArea.Height - h - 10
	if maxY < minY {
		y = minY
	} else {
		y = min(max(y, minY), maxY)
	}
	return x, y
}

func computePopupPosition(cursor mygo.Point, workArea mygo.Rectangle, w, h int, mode string, hasLast bool, lastX, lastY int) (int, int) {
	switch settings.NormalizePopupPosition(mode) {
	case settings.PopupCenter:
		x := workArea.X + (workArea.Width-w)/2
		y := workArea.Y + (workArea.Height-h)/3
		return clampToWorkArea(workArea, x, y, w, h)
	case settings.PopupLast:
		if hasLast {
			return clampToWorkArea(workArea, lastX, lastY, w, h)
		}
	}
	// Default: near mouse cursor, flipping above cursor if near bottom edge.
	x := cursor.X - 48
	y := cursor.Y + 14
	if y+h > workArea.Y+workArea.Height-10 {
		y = cursor.Y - h - 14
	}
	return clampToWorkArea(workArea, x, y, w, h)
}

func main() {
	kitplatform.ConfigureTrayMemory(0, 0)
	repairInstallation := appkit.NewRepairFunc(setupKitConfig(currentVersion()))

	if handled, code, err := appkit.HandleSetupCLI(context.Background(), os.Args[0], os.Args[1:], appkit.SetupCLIConfig{
		KitConfig: setupKitConfig(currentVersion()),
		BuildUI: func(opts kitsetup.Options, eng *kitsetup.Engine) setupui.Config {
			app.RegisterIcons()
			lang := i18n.Resolve(i18n.System, mygo.App.PreferredLanguages())
			return setupui.Config{
				AppName:             appDisplayName,
				AppExeName:          appExeName,
				InstallDirName:      "LiteClip",
				Version:             currentVersion(),
				FallbackIcon:        "clipboard",
				BrandIcon:           setupui.BrandBitmapIcon(app.WindowIcon(), "clipboard"),
				WindowIcon:          app.WindowIcon(),
				Lang:                lang,
				Options:             opts,
				Engine:              setupui.NewKitEngine(eng),
				ShowRemoveData:      true,
				SupportsSilentStart: true,
				UseHandOffUninstall: true,
				UpgradeSubtitle:     localizedSetupText(i18n.N("Your clipboard history and pinned snippets stay untouched.")),
				UninstallSubtitle:   localizedSetupText(i18n.N("This removes Lite Clip and its shortcuts. Your history stays unless selected below.")),
				RemoveDataTitle:     localizedSetupText(i18n.N("Also delete clipboard history and settings")),
				RemoveDataSubtitle:  localizedSetupText(i18n.N("Removes local history, cached images, and preferences.")),
				FormatError: func(err error, lang string) string {
					var running *kitsetup.ErrProcessesRunning
					if errors.As(err, &running) {
						return i18n.Translate(lang, i18n.N("Lite Clip is running. Close it, then try again."))
					}
					return ""
				},
			}
		},
	}); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	demo := flag.Bool("demo", false, "预览界面并使用模拟剪贴板历史")
	dataOverride := flag.String("data-dir", "", "指定应用数据目录")
	minimized := flag.Bool("minimized", false, "静默启动：仅驻留系统托盘")
	flag.Parse()
	startHidden := *minimized || kitplatform.HasMinimizedFlag(os.Args[1:])

	mygo.App.SetName(appDisplayName)
	if !*demo && !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})

	dataDir := strings.TrimSpace(*dataOverride)
	if dataDir == "" {
		if *demo {
			tmp, err := os.MkdirTemp("", "lite-clip-demo-")
			if err != nil {
				log.Fatal(err)
			}
			defer os.RemoveAll(tmp)
			dataDir = tmp
		} else if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
			dataDir = dir
		} else if base, err := os.UserConfigDir(); err == nil && base != "" {
			dataDir = filepath.Join(base, appDisplayName)
		}
	}
	if dataDir != "" {
		_ = os.MkdirAll(dataDir, 0o700)
	}

	settingsStore := settings.NewStore(dataDir)
	cfg, _ := settingsStore.Load()
	if runtime.GOOS == "windows" && !*demo {
		readEnabled, readSilent := startupui.RegistryReader(appDisplayName)
		cfg.LaunchAtStartup, cfg.StartMinimized = readEnabled(), readSilent()
	}

	sysLocale := systemUILocale(mygo.App.PreferredLanguages())
	i18n.SetLanguage(i18n.Resolve(cfg.Language, []string{sysLocale}))
	appkit.ApplyThemeSource(cfg.Theme)

	clipStore := clip.NewStore(dataDir, cfg.MaxItems)
	_ = clipStore.SetRetentionDays(cfg.RetentionDays)
	if !*demo {
		_ = clipStore.Load()
	}

	a := app.New(clipStore, settingsStore, cfg)
	a.SystemLocale = sysLocale
	a.DataDir = dataDir
	if *demo {
		a.SeedDemo()
	}
	a.SystemDark = mygo.Theme.IsDark
	a.GetClipSeq = winclip.ClipboardSequenceNumber
	a.ApplyTheme = appkit.ApplyThemeSource
	if runtime.GOOS == "windows" && !*demo {
		a.ApplyStartup = startupui.RegistryApplier(appDisplayName, os.Executable)
	}
	a.WriteText = func(text string) { mygo.Clipboard.WriteText(text) }
	a.WriteHTML = func(text, html string) {
		data := transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.HTML, []byte(html)),
			transfer.Bytes(transfer.Text, []byte(text)),
		))
		if err := mygo.Clipboard.Write(data); err != nil {
			mygo.Clipboard.WriteText(text)
		}
	}
	a.WriteImage = func(data []byte) error { return mygo.Clipboard.WriteImage(data) }
	a.WriteFiles = func(paths []string) error { return mygo.Clipboard.WriteFiles(paths...) }
	a.OpenURL = func(u string) { _ = mygo.Shell.OpenExternal(u) }
	a.OpenDataDir = func() {
		if dataDir != "" {
			_ = mygo.Shell.OpenPath(dataDir)
		}
	}
	a.RevealFile = func(p string) { mygo.Shell.ShowItemInFolder(p) }
	a.Notify = func(title, body string) {
		n := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body})
		_ = n.Show()
	}

	var (
		showMu       sync.Mutex
		showPanelFn  func()
		prevTargetHW uintptr
		hasLastPos   bool
		lastPanelX   int
		lastPanelY   int
	)
	mygo.App.OnSecondInstance(func([]string, string) {
		showMu.Lock()
		fn := showPanelFn
		showMu.Unlock()
		if fn != nil {
			fn()
		}
	})

	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()

	mygo.App.WhenReady(func() {
		var alive atomic.Bool
		alive.Store(true)
		var quitting atomic.Bool
		var hidingForPaste atomic.Bool
		var dialogOpen atomic.Bool

		sysMat := kitplatform.SupportsSystemMaterial()
		allowTrans := runtime.GOOS != "linux"

		// Window 1: Compact floating Arc Glass clipboard panel.
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           appDisplayName,
			Panel:           true,
			Hidden:          true,
			Frameless:       true,
			Transparent:     true,
			CornerRadius:    14,
			Width:           defaultPanelWidth,
			Height:          defaultPanelHeight,
			MinWidth:        360,
			MinHeight:       420,
			StateKey:        "main-panel",
			Vibrancy:        appkit.WindowVibrancy(a.Settings.WindowMaterial, sysMat),
			BackgroundColor: appkit.WindowBackground(a.Settings.WindowMaterial, allowTrans, sysMat),
			Content:         ui.View(a.View),
		})
		_ = win.SetIcon(app.WindowIcon())
		a.WindowCornerRadius = func() float32 { return float32(win.CornerRadius()) }

		// Window 2: Dedicated standard native Settings window (independent of floating popup).
		settingsWin := mygo.NewWindow(mygo.WindowOptions{
			Title:           i18n.T("Lite Clip Settings"),
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  38,
			Hidden:          true,
			Transparent:     true,
			Width:           780,
			Height:          580,
			MinWidth:        660,
			MinHeight:       460,
			StateKey:        "settings-window",
			Vibrancy:        appkit.WindowVibrancy(a.Settings.WindowMaterial, sysMat),
			BackgroundColor: appkit.WindowBackground(a.Settings.WindowMaterial, allowTrans, sysMat),
			Content:         ui.View(a.SettingsView),
		})
		_ = settingsWin.SetIcon(app.WindowIcon())

		idleTrimmer := appkit.NewWindowIdleTrimmer(win, alive.Load, kitplatform.DefaultIdleTrimDelay)

		a.Dispatch = func(fn func()) {
			if !alive.Load() {
				return
			}
			win.Update(func() {
				if alive.Load() {
					fn()
				}
			})
		}
		a.ApplyMaterial = func(mode string, _ float64) {
			if !alive.Load() {
				return
			}
			appkit.ApplyWindowMaterial(win, mode)
			appkit.ApplyWindowMaterial(settingsWin, mode)
		}

		// Wire signed auto-updater via lite-ui/appkit + lite-kit/updater.
		if !*demo {
			provider := appkit.NewMyGoUpdaterProvider(appkit.MyGoUpdaterOptions{
				ReleaseURLBase: releaseURLBase,
				Repair:         repairInstallation,
			})
			a.Updates = app.NewUpdateController(a, provider, currentVersion(), runtime.GOARCH, func() {
				quitting.Store(true)
				mygo.App.Relaunch()
			})
			a.Updates.Start(appCtx)
		} else {
			a.Updates = app.NewUpdateController(a, nil, currentVersion(), runtime.GOARCH, nil)
		}

		hidePanel := func() {
			if !alive.Load() {
				return
			}
			if win.IsVisible() {
				b := win.Bounds()
				showMu.Lock()
				hasLastPos = true
				lastPanelX = b.X
				lastPanelY = b.Y
				showMu.Unlock()
			}
			win.Hide()
			a.ReleaseImageCache()
			idleTrimmer.Schedule()
		}
		a.HidePanel = hidePanel

		showSettingsWindow := func() {
			if !alive.Load() {
				return
			}
			settingsWin.SetTitle(i18n.T("Lite Clip Settings"))
			settingsWin.Update(func() {
				a.PrepareSettings()
			})
			settingsWin.Show()
			settingsWin.Focus()
		}
		hideSettingsWindow := func() {
			if !alive.Load() {
				return
			}
			settingsWin.Hide()
		}
		a.ShowSettingsWindow = showSettingsWindow
		a.HideSettingsWindow = hideSettingsWindow

		showPanel := func() {
			if !alive.Load() {
				return
			}
			idleTrimmer.Cancel()
			if !win.IsVisible() {
				fg := winclip.CaptureForeground()
				if fg.HWND != 0 && !fg.IsTaskbar && !fg.IsSelf {
					showMu.Lock()
					prevTargetHW = fg.HWND
					showMu.Unlock()
				}
			}
			cursor := mygo.Screen.CursorScreenPoint()
			d := mygo.Screen.DisplayNearestPoint(cursor)
			w, h := win.Size()
			if w <= 0 {
				w = defaultPanelWidth
			}
			if h <= 0 {
				h = defaultPanelHeight
			}
			showMu.Lock()
			hl, lx, ly := hasLastPos, lastPanelX, lastPanelY
			showMu.Unlock()
			x, y := computePopupPosition(cursor, d.WorkArea, w, h, a.Settings.PopupPosition, hl, lx, ly)
			win.SetPosition(x, y)
			win.Update(func() {
				a.PrepareForShow()
			})
			win.Show()
			win.Focus()
		}

		togglePanel := func() {
			if !alive.Load() {
				return
			}
			if win.IsVisible() {
				hidePanel()
			} else {
				showPanel()
			}
		}

		showMu.Lock()
		showPanelFn = showPanel
		showMu.Unlock()
		a.ShowPanel = showPanel

		a.AfterPaste = func() {
			hidingForPaste.Store(true)
			showMu.Lock()
			target := prevTargetHW
			showMu.Unlock()
			go func() {
				defer hidingForPaste.Store(false)
				res := winclip.RestoreAndPaste(target)
				if res == winclip.PasteElevated && a.Notify != nil {
					a.Notify(appDisplayName, i18n.T("Target window is elevated — copied to clipboard, press Ctrl+V"))
				} else if res == winclip.PasteUnsupported && a.Notify != nil {
					a.Notify(appDisplayName, i18n.T("Copied to clipboard (press Ctrl+V to paste)"))
				}
			}()
		}

		a.SaveImage = func(e clip.Entry) {
			raw, err := a.ReadEntryImage(e)
			if err != nil {
				a.ShowToast(i18n.Tf("Couldn't read image: %s", err), true)
				return
			}
			dialogOpen.Store(true)
			go func() {
				defer dialogOpen.Store(false)
				savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
					Parent:      win,
					Title:       i18n.T("Save clipboard image"),
					DefaultPath: "clipboard-" + e.ID[:min(8, len(e.ID))] + ".png",
					Filters:     []mygo.FileFilter{{Name: "PNG Image", Extensions: []string{"png"}}},
				})
				if err != nil || strings.TrimSpace(savePath) == "" {
					return
				}
				if werr := atomicfile.WriteFile(savePath, raw, 0o644); werr != nil {
					a.Dispatch(func() { a.ShowToast(i18n.Tf("Couldn't save image: %s", werr), true) })
					return
				}
				a.Dispatch(func() { a.ShowToast(i18n.Tf("Saved image to %s", filepath.Base(savePath)), false) })
			}()
		}

		a.ExportPinned = func() {
			data, err := a.Store.ExportPinnedJSON()
			if err != nil {
				a.ShowSettingsToast(i18n.Tf("Couldn't export snippets: %s", err), true)
				return
			}
			parentWin := settingsWin
			if !settingsWin.IsVisible() {
				parentWin = win
			}
			dialogOpen.Store(true)
			go func() {
				defer dialogOpen.Store(false)
				savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
					Parent:      parentWin,
					Title:       i18n.T("Export pinned snippets"),
					DefaultPath: "lite-clip-pinned.json",
					Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
				})
				if err != nil || strings.TrimSpace(savePath) == "" {
					return
				}
				if werr := atomicfile.WriteFile(savePath, data, 0o600); werr != nil {
					a.Dispatch(func() { a.ShowSettingsToast(i18n.Tf("Couldn't export snippets: %s", werr), true) })
					return
				}
				a.Dispatch(func() { a.ShowSettingsToast(i18n.Tf("Exported pinned snippets to %s", filepath.Base(savePath)), false) })
			}()
		}

		a.ImportPinned = func() {
			parentWin := settingsWin
			if !settingsWin.IsVisible() {
				parentWin = win
			}
			dialogOpen.Store(true)
			go func() {
				defer dialogOpen.Store(false)
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:  parentWin,
					Title:   i18n.T("Import pinned snippets"),
					Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
				})
				if err != nil || len(paths) == 0 {
					return
				}
				raw, rerr := atomicfile.ReadLimited(paths[0], clip.MaxImportBytes)
				if rerr != nil {
					a.Dispatch(func() { a.ShowSettingsToast(i18n.Tf("Couldn't import snippets: %s", rerr), true) })
					return
				}
				n, ierr := a.Store.ImportJSON(raw)
				a.Dispatch(func() {
					if ierr != nil {
						a.ShowSettingsToast(i18n.Tf("Couldn't import snippets: %s", ierr), true)
						return
					}
					a.RefreshItems()
					if n == 0 {
						a.ShowSettingsToast(i18n.T("No new snippets to import"), false)
					} else {
						a.ShowSettingsToast(i18n.Tf("Imported %d snippets", n), false)
					}
				})
			}()
		}

		win.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting && !quitting.Load() {
				e.PreventDefault()
				hidePanel()
			}
		})
		win.OnBlur(func() {
			if !alive.Load() || quitting.Load() || hidingForPaste.Load() || dialogOpen.Load() {
				return
			}
			if a.Settings.HideOnBlur && !a.KeepOpen.Peek() && !a.ConfirmClearOpen.Peek() && !a.Editing.Peek() {
				hidePanel()
			}
		})

		settingsWin.OnClose(func(e *mygo.CloseEvent) {
			if !e.Quitting && !quitting.Load() {
				e.PreventDefault()
				a.FlushSettingsDrafts()
				settingsWin.Hide()
			}
		})

		// Global shortcut registration with visible conflict reporting.
		activeHotkey := ""
		registerHotkey := func(next string) error {
			if activeHotkey != "" && activeHotkey != next {
				mygo.GlobalShortcut.Unregister(activeHotkey)
			}
			if err := mygo.GlobalShortcut.Register(next, togglePanel); err != nil {
				if activeHotkey != "" && activeHotkey != next {
					_ = mygo.GlobalShortcut.Register(activeHotkey, togglePanel)
				}
				return err
			}
			activeHotkey = next
			return nil
		}
		a.ApplyHotkey = registerHotkey
		if err := registerHotkey(a.Settings.Hotkey); err != nil {
			log.Printf("global shortcut %s unavailable: %v", a.Settings.Hotkey, err)
			a.HotkeyError.Set(i18n.Tf("Global hotkey %s is already in use — change it in Settings.", a.Settings.Hotkey))
		}

		// Keep relative timestamps synchronized every 30s while main panel is open.
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-appCtx.Done():
					return
				case <-ticker.C:
					if alive.Load() && win.IsVisible() {
						a.Dispatch(func() { a.TickClock() })
					}
				}
			}
		}()

		// Coalesced native clipboard listener with Win32 sequence-number echo suppression.
		var (
			stopClip  func()
			clipMu    sync.Mutex
			clipTimer *time.Timer
		)
		captureClipboardNow := func() {
			if !alive.Load() || a.Paused.Peek() {
				return
			}
			seq := winclip.ClipboardSequenceNumber()
			if a.IsSelfSequence(seq) {
				return
			}
			if winclip.ClipboardIsPrivate() {
				return
			}
			fg := winclip.CaptureForeground()
			for attempt := 0; attempt < 3; attempt++ {
				if files, err := mygo.Clipboard.ReadFiles(); err == nil && len(files) > 0 {
					a.Dispatch(func() { a.RecordFiles(files, fg.ProcessName) })
					return
				}
				if imgBytes := mygo.Clipboard.ReadImage(); len(imgBytes) > 0 {
					a.Dispatch(func() { a.RecordImage(imgBytes, fg.ProcessName) })
					return
				}
				if text := mygo.Clipboard.ReadText(); strings.TrimSpace(text) != "" {
					html := mygo.Clipboard.ReadHTML()
					a.Dispatch(func() { a.RecordTextWithHTML(text, html, fg.ProcessName) })
					return
				}
				if attempt < 2 {
					time.Sleep(25 * time.Millisecond)
				}
			}
		}
		if !*demo {
			stopClip = mygo.Clipboard.OnChanged(func() {
				if !alive.Load() || a.Paused.Peek() {
					return
				}
				clipMu.Lock()
				if clipTimer != nil {
					clipTimer.Stop()
				}
				clipTimer = time.AfterFunc(clipDebounceDur, captureClipboardNow)
				clipMu.Unlock()
			})
			go func() {
				time.Sleep(150 * time.Millisecond)
				captureClipboardNow()
			}()
			go func() {
				ticker := time.NewTicker(time.Hour)
				defer ticker.Stop()
				for {
					select {
					case <-appCtx.Done():
						return
					case <-ticker.C:
						if n, _ := a.Store.PruneExpired(); n > 0 {
							a.Dispatch(func() {
								a.RefreshItems()
								if a.OnTraySync != nil {
									a.OnTraySync()
								}
							})
						}
					}
				}
			}()
		}

		// System tray icon & shared Arc tray panel (Settings opens the standalone window without forcing clipboard open).
		var tray *mygo.Tray
		var trayPanel *trayui.Controller
		a.Quit = func() {
			quitting.Store(true)
			mygo.App.Quit()
		}
		syncTray := func() {
			if tray == nil {
				return
			}
			switch {
			case a.HotkeyError.Peek() != "":
				tray.SetToolTip(i18n.Tf("Lite Clip · Hotkey conflict (%s)", a.Settings.Hotkey))
			case a.Paused.Peek():
				tray.SetToolTip(i18n.T("Lite Clip · Paused"))
			default:
				tray.SetToolTip(i18n.Tf("Lite Clip · %d items", a.Store.Count()))
			}
			if a.Paused.Peek() {
				_ = tray.SetIcon(app.TrayIconPaused(), false)
			} else {
				_ = tray.SetIcon(app.TrayIcon(), false)
			}
			if trayPanel != nil && runtime.GOOS == "linux" {
				tray.SetMenu(trayPanel.Menu())
			}
		}
		a.OnTraySync = syncTray

		initTip := i18n.Tf("Lite Clip · %d items", a.Store.Count())
		if a.HotkeyError.Peek() != "" {
			initTip = i18n.Tf("Lite Clip · Hotkey conflict (%s)", a.Settings.Hotkey)
		}
		if tr, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    app.TrayIcon(),
			ToolTip: initTip,
		}); err == nil {
			tray = tr
			trayPanel = trayui.New(tr, a.TrayPanel, trayui.Options{
				Tokens: a.Tokens,
				Font:   a.UIFontStack(),
				Width:  300,
			})
			tray.OnClick(togglePanel)
			if runtime.GOOS == "linux" {
				tray.SetMenu(trayPanel.Menu())
			} else {
				tray.OnRightClick(trayPanel.Toggle)
			}
			appkit.ConfirmMinimizedStart(startHidden, true)
		} else {
			log.Printf("tray unavailable: %v", err)
		}

		mygo.App.OnQuit(func() {
			alive.Store(false)
			quitting.Store(true)
			a.FlushSettingsDrafts()
			cancelApp()
			idleTrimmer.Close()
			if a.Updates != nil {
				a.Updates.Close()
			}
			clipMu.Lock()
			if clipTimer != nil {
				clipTimer.Stop()
			}
			clipMu.Unlock()
			mygo.GlobalShortcut.UnregisterAll()
			if stopClip != nil {
				stopClip()
			}
			if trayPanel != nil {
				trayPanel.Close()
			}
			if tray != nil {
				tray.Destroy()
			}
		})

		if !startHidden || tray == nil {
			showPanel()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// systemUILocale returns the first OS preferred UI language tag that the app
// is translated into (zh/en), or the first tag otherwise. mygo.App.Locale()
// must not be used here: it reports the language the app itself is written in
// (English without mygo catalogs), not the user's system language.
func systemUILocale(prefs []string) string {
	for _, tag := range prefs {
		base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
		if base == "zh" || base == "en" {
			return tag
		}
	}
	if len(prefs) > 0 {
		return prefs[0]
	}
	return ""
}
