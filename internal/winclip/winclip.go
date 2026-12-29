// Package winclip encapsulates OS-level clipboard privacy inspection,
// sequence-number self-echo tracking, foreground source-process identification,
// and focus-restoring Ctrl+V paste without cgo.
package winclip

import "strings"

// PasteResult describes the outcome of attempting to restore focus to the
// previously active window and trigger a synthetic Ctrl+V paste.
type PasteResult int

const (
	PasteOK PasteResult = iota
	// PasteElevated means the target window is running at a higher integrity
	// level (UIPI blocked SendInput), so the user should press Ctrl+V manually.
	PasteElevated
	// PasteUnsupported means synthetic auto-paste is unavailable on this OS.
	PasteUnsupported
)

// ForegroundInfo captures the active foreground window handle, its process
// executable name, and whether it belongs to the Windows taskbar or Lite Clip
// itself (so focus restoration never targets the taskbar or ourselves).
type ForegroundInfo struct {
	HWND        uintptr
	ProcessName string
	IsTaskbar   bool
	IsSelf      bool
}

// pasteChord selects the synthetic key sequence used to paste in the target window.
type pasteChord int

const (
	pasteCtrlV pasteChord = iota
	pasteCtrlShiftV
	pasteShiftInsert
)

var terminalProcesses = map[string]bool{
	"conhost.exe":     true,
	"openconsole.exe": true,
	"cmd.exe":         true,
	"powershell.exe":  true,
	"pwsh.exe":        true,
	"wsl.exe":         true,
	"bash.exe":        true,
	"wsltty.exe":      true,
	"mintty.exe":      true,
	"alacritty.exe":   true,
	"wezterm-gui.exe": true,
	"wezterm.exe":     true,
	"putty.exe":       true,
	"kitty.exe":       true,
	"hyper.exe":       true,
	"tabby.exe":       true,
	"conemu.exe":      true,
	"conemu64.exe":    true,
	"terminus.exe":    true,
}

var terminalClasses = map[string]bool{
	"consolewindowclass":            true,
	"cascadia_hosting_window_class": true,
	"mintty":                        true,
	"putty":                         true,
	"alacritty":                     true,
	"org.wezfurlong.wezterm":        true,
	"kitty":                         true,
}

// pasteChordFor picks the paste shortcut for a target window. Windows Terminal
// accepts Ctrl+Shift+V; legacy consoles, mintty/Git Bash and other terminals
// accept Shift+Insert; regular apps keep Ctrl+V.
func pasteChordFor(processName, className string) pasteChord {
	p := strings.ToLower(strings.TrimSpace(processName))
	c := strings.ToLower(strings.TrimSpace(className))
	switch {
	case p == "windowsterminal.exe" || c == "cascadia_hosting_window_class":
		return pasteCtrlShiftV
	case p == "tern.exe" || c == "stencilwindow":
		// Tern's terminal and agent chats paste with Shift+Insert on Windows;
		// Ctrl+V is passed to the program (Claude Code uses it for images).
		return pasteShiftInsert
	case c == "consolewindowclass" || terminalProcesses[p] || terminalClasses[c]:
		return pasteShiftInsert
	}
	return pasteCtrlV
}
