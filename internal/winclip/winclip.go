// Package winclip encapsulates OS-level clipboard privacy inspection,
// sequence-number self-echo tracking, foreground source-process identification,
// and focus-restoring Ctrl+V paste without cgo.
package winclip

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
