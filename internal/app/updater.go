package app

import (
	"context"
	"runtime"

	kitupdater "github.com/11ximi/lite-kit/updater"
	"github.com/11ximi/lite-ui/appkit"
	"github.com/11ximi/lite-ui/updateui"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-clip/internal/clip"
	"github.com/11ximi/lite-clip/internal/i18n"
)

// UpdateController wraps lite-kit/updater.Controller with fine-grained MyGo
// signals for lite-ui/updateui.Section.
type UpdateController struct {
	app         *App
	ctrl        *kitupdater.Controller
	version     string
	arch        string
	snapSig     *ui.Signal[kitupdater.Snapshot]
	progressSig *ui.Signal[float64]
	stageSig    *ui.Signal[string]
	onRelaunch  func()
}

// NewUpdateController constructs an UpdateController using provider (typically
// appkit.NewMyGoUpdaterProvider in production or a test fake in unit tests).
func NewUpdateController(a *App, provider kitupdater.Provider, version, arch string, onRelaunch func()) *UpdateController {
	if arch == "" {
		arch = runtime.GOARCH
	}
	u := &UpdateController{
		app:         a,
		version:     version,
		arch:        arch,
		snapSig:     ui.NewSignalFunc(kitupdater.Snapshot{}, nil),
		progressSig: ui.NewSignal(-1.0),
		stageSig:    ui.NewSignal(""),
		onRelaunch:  onRelaunch,
	}
	formatDownloading := func(done, total int64) string {
		if total > 0 {
			return i18n.Tf("Downloading %s / %s…", clip.FormatBytes(done), clip.FormatBytes(total))
		}
		return i18n.T("Downloading…")
	}
	throttle := kitupdater.DefaultProgressThrottle
	if a.Dispatch == nil {
		throttle = -1
	}
	u.ctrl = kitupdater.New(kitupdater.Options{
		Provider:         provider,
		AutoCheck:        a.Settings.AutoCheckUpdates,
		AutoInstall:      a.Settings.AutoInstallUpdates,
		FirstCheckDelay:  kitupdater.DefaultFirstCheckDelay,
		CheckInterval:    kitupdater.DefaultCheckInterval,
		ProgressThrottle: throttle,
		Dispatch:         a.Dispatch,
		OnChange: func(s kitupdater.Snapshot) {
			appkit.SyncUpdateSignals(s, u.progressSig, u.stageSig, formatDownloading)
			if s.State == kitupdater.StateDownloading && s.Downloaded > 0 {
				return
			}
			u.snapSig.Set(s)
		},
		OnInstalled: func(s kitupdater.Snapshot) {
			a.ShowToast(i18n.Tf("Lite Clip %s is ready after restart.", s.Version), false)
		},
		OnRelaunch: func() {
			if u.onRelaunch != nil {
				u.onRelaunch()
			}
		},
	})
	u.snapSig.Set(u.ctrl.Snapshot())
	return u
}

// Start begins periodic background update checks until ctx is canceled or Close is called.
func (u *UpdateController) Start(ctx context.Context) {
	if u != nil && u.ctrl != nil {
		u.ctrl.Start(ctx)
	}
}

// Close stops periodic update checks.
func (u *UpdateController) Close() {
	if u != nil && u.ctrl != nil {
		u.ctrl.Close()
	}
}

// UIState builds the current lite-ui/updateui.State from the tracked snapshot signal.
func (u *UpdateController) UIState() updateui.State {
	if u == nil {
		return updateui.State{
			AppName:        "Lite Clip",
			CurrentVersion: Version,
			Arch:           runtime.GOARCH,
		}
	}
	snap := u.snapSig.Get()
	return appkit.SnapshotToUIState(snap, appkit.UpdateDisplayMeta{
		AppName:          "Lite Clip",
		CurrentVersion:   u.version,
		Arch:             u.arch,
		AutoCheck:        u.app.Settings.AutoCheckUpdates,
		AutoInstall:      u.app.Settings.AutoInstallUpdates,
		UnsupportedError: i18n.T("Automatic updates are unavailable in this build."),
		FormatError: func(s kitupdater.Snapshot) string {
			if s.Err == nil {
				return ""
			}
			return i18n.Tf("Update failed: %s", s.Err.Error())
		},
		FormatDownloading: func(done, total int64) string {
			if total > 0 {
				return i18n.Tf("Downloading %s / %s…", clip.FormatBytes(done), clip.FormatBytes(total))
			}
			return i18n.T("Downloading…")
		},
	})
}

func (u *UpdateController) SetAutoCheck(enabled bool) {
	if u != nil && u.ctrl != nil {
		u.ctrl.SetAutoCheck(enabled)
	}
}

func (u *UpdateController) SetAutoInstall(enabled bool) {
	if u != nil && u.ctrl != nil {
		u.ctrl.SetAutoInstall(enabled)
	}
}

func (u *UpdateController) CheckManual() {
	if u != nil && u.ctrl != nil {
		u.ctrl.Check(true)
	}
}

func (u *UpdateController) Download() {
	if u != nil && u.ctrl != nil {
		u.ctrl.Download()
	}
}

func (u *UpdateController) Install(forceNow bool) {
	if u != nil && u.ctrl != nil {
		u.ctrl.Install(forceNow)
	}
}
