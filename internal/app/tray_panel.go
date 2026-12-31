package app

import (
	"github.com/11ximi/lite-ui/trayui"

	"github.com/11ximi/lite-clip/internal/i18n"
)

// TrayPanel builds the shared Arc tray panel snapshot for Lite Clip.
func (a *App) TrayPanel() trayui.Panel {
	paused := a.Paused.Peek()
	pauseLabel := i18n.T("Pause recording")
	pauseIcon := "pause"
	if paused {
		pauseLabel = i18n.T("Resume recording")
		pauseIcon = "play"
	}

	showRow := trayui.Row{
		Key:   "show",
		Icon:  "clipboard",
		Label: i18n.T("Show Lite Clip"),
		Hint:  a.Settings.Hotkey,
		OnClick: func() {
			if a.ShowPanel != nil {
				a.ShowPanel()
			}
		},
	}
	pauseRow := trayui.Row{
		Key:   "pause",
		Icon:  pauseIcon,
		Label: pauseLabel,
		OnClick: func() {
			a.trayDispatch(func() { a.TogglePause() })
		},
	}
	settingsRow := trayui.Row{
		Key:   "settings",
		Icon:  "settings",
		Label: i18n.T("Settings"),
		OnClick: func() {
			if a.ShowSettingsWindow != nil {
				a.ShowSettingsWindow()
			}
		},
	}
	clearRow := trayui.Row{
		Key:    "clear-unpinned",
		Icon:   "trash",
		Label:  i18n.T("Clear unpinned history"),
		Danger: true,
		OnClick: func() {
			if a.ShowPanel != nil {
				a.ShowPanel()
			}
			a.trayDispatch(func() { a.RequestClearUnpinned() })
		},
	}
	quitRow := trayui.Row{
		Key:   "quit",
		Icon:  "power",
		Label: i18n.T("Quit"),
		OnClick: func() {
			if a.Quit != nil {
				a.Quit()
			}
		},
	}

	return trayui.Panel{
		Sections: []trayui.Section{
			{Rows: []trayui.Row{showRow, pauseRow, settingsRow}},
			{Rows: []trayui.Row{clearRow}},
			{Rows: []trayui.Row{quitRow}},
		},
	}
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
