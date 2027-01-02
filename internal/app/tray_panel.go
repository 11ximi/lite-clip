package app

import (
	"github.com/11ximi/lite-ui/trayui"

	"github.com/11ximi/lite-clip/internal/i18n"
)

// TrayPanel builds the shared Arc tray panel snapshot for Lite Clip using the
// Lite-family skeleton: Show window, app-specific pause/resume, Settings… and
// Quit. Clearing unpinned history stays in the main window and Settings.
func (a *App) TrayPanel() trayui.Panel {
	paused := a.Paused.Peek()
	pauseLabel := i18n.T("Pause recording")
	pauseIcon := "pause"
	if paused {
		pauseLabel = i18n.T("Resume recording")
		pauseIcon = "play"
	}

	pauseRow := trayui.Row{
		Key:   "pause",
		Icon:  pauseIcon,
		Label: pauseLabel,
		OnClick: func() {
			a.trayDispatch(func() { a.TogglePause() })
		},
	}

	return trayui.FamilyPanel(trayui.FamilyOptions{
		Labels: trayui.FamilyLabels{
			Show:     i18n.T("Show window"),
			Settings: i18n.T("Settings…"),
			Quit:     i18n.T("Quit"),
		},
		ShowHint: a.Settings.Hotkey,
		Show: func() {
			if a.ShowPanel != nil {
				a.ShowPanel()
			}
		},
		Settings: func() {
			if a.ShowSettingsWindow != nil {
				a.ShowSettingsWindow()
			}
		},
		Quit: func() {
			if a.Quit != nil {
				a.Quit()
			}
		},
		Extra: []trayui.Section{{Rows: []trayui.Row{pauseRow}}},
	})
}

// trayDispatch runs fn on the UI thread through the main panel host, or
// directly when no host is wired (tests).
func (a *App) trayDispatch(fn func()) {
	if a.Dispatch != nil {
		a.Dispatch(fn)
		return
	}
	fn()
}
