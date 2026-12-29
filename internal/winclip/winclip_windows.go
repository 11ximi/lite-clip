//go:build windows

package winclip

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW              = user32.NewProc("GetClassNameW")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	procIsWindow                   = user32.NewProc("IsWindow")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procIsClipboardFormatAvail     = user32.NewProc("IsClipboardFormatAvailable")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSendInput                  = user32.NewProc("SendInput")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")

	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
)

const (
	inputKeyboard   = 1
	keyeventfKeyUp  = 0x0002
	vkControl       = 0x11
	vkMenu          = 0x12 // Alt
	vkLMenu         = 0xA4
	vkRMenu         = 0xA5
	vkShift         = 0x10
	vkLShift        = 0xA0
	vkRShift        = 0xA1
	vkV             = 0x56
	vkInsert        = 0x2D
	processQueryLim = 0x1000
)

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// inputStruct matches the Win32 INPUT layout on 64-bit Windows (40 bytes).
type inputStruct struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte
}

var (
	privacyFmtOnce sync.Once
	fmtExclude     uint32
	fmtCanHistory  uint32
)

func initPrivacyFormats() {
	privacyFmtOnce.Do(func() {
		if name, err := windows.UTF16PtrFromString("ExcludeClipboardContentFromMonitorProcessing"); err == nil {
			r, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
			fmtExclude = uint32(r)
		}
		if name, err := windows.UTF16PtrFromString("CanIncludeInClipboardHistory"); err == nil {
			r, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
			fmtCanHistory = uint32(r)
		}
	})
}

// ClipboardSequenceNumber returns Windows' monotonic clipboard sequence counter,
// enabling exact self-write echo suppression for images, HTML, files, and text.
func ClipboardSequenceNumber() uint32 {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(r)
}

// CaptureForeground returns the current foreground window handle, executable
// basename, and whether it is a Windows taskbar/tray shell window or our own process.
func CaptureForeground() ForegroundInfo {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return ForegroundInfo{}
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	cls := windowClassName(hwnd)
	isTaskbar := strings.EqualFold(cls, "Shell_TrayWnd") ||
		strings.EqualFold(cls, "Shell_SecondaryTrayWnd") ||
		strings.EqualFold(cls, "NotifyIconOverflowWindow") ||
		strings.EqualFold(cls, "TopLevelWindowForOverflowXamlIsland")
	isSelf := pid != 0 && int(pid) == os.Getpid()
	info := ForegroundInfo{
		HWND:      hwnd,
		IsTaskbar: isTaskbar,
		IsSelf:    isSelf,
	}
	if pid != 0 {
		info.ProcessName = processBaseName(pid)
	}
	return info
}

func windowClassName(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func processBaseName(pid uint32) string {
	h, err := windows.OpenProcess(processQueryLim, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:size]))
}

// ClipboardIsPrivate reports whether the current Windows clipboard carries a
// password-manager or system privacy marker asking clipboard history tools to
// skip recording it. If CanIncludeInClipboardHistory is present and the
// clipboard cannot be opened after brief retries, it fails closed (returns true)
// so sensitive credentials are never accidentally recorded.
func ClipboardIsPrivate() bool {
	initPrivacyFormats()
	if fmtExclude != 0 {
		if r, _, _ := procIsClipboardFormatAvail.Call(uintptr(fmtExclude)); r != 0 {
			return true
		}
	}
	if fmtCanHistory != 0 {
		if r, _, _ := procIsClipboardFormatAvail.Call(uintptr(fmtCanHistory)); r != 0 {
			for attempt := 0; attempt < 3; attempt++ {
				if ok, _, _ := procOpenClipboard.Call(0); ok != 0 {
					defer procCloseClipboard.Call()
					hMem, _, _ := procGetClipboardData.Call(uintptr(fmtCanHistory))
					if hMem != 0 {
						ptr, _, _ := procGlobalLock.Call(hMem)
						if ptr != 0 {
							val := *(*uint32)(unsafe.Pointer(ptr))
							_, _, _ = procGlobalUnlock.Call(hMem)
							return val == 0
						}
					}
					return false
				}
				time.Sleep(15 * time.Millisecond)
			}
			// Fail closed: privacy format is present but lock could not be inspected.
			return true
		}
	}
	return false
}

// RestoreAndPaste returns keyboard focus to targetHWND, waits briefly for
// foreground transition (up to 150ms), releases held Alt/Shift modifiers, and
// sends Ctrl+V. If targetHWND is elevated above our integrity level (UIPI), it
// reports PasteElevated so the UI can notify the user to press Ctrl+V manually.
func RestoreAndPaste(targetHWND uintptr) PasteResult {
	if targetHWND != 0 {
		if valid, _, _ := procIsWindow.Call(targetHWND); valid != 0 {
			if isWindowElevated(targetHWND) {
				_, _, _ = procSetForegroundWindow.Call(targetHWND)
				return PasteElevated
			}
			_, _, _ = procSetForegroundWindow.Call(targetHWND)
			deadline := time.Now().Add(150 * time.Millisecond)
			for time.Now().Before(deadline) {
				fg, _, _ := procGetForegroundWindow.Call()
				if fg == targetHWND {
					break
				}
				time.Sleep(15 * time.Millisecond)
			}
		}
	} else {
		time.Sleep(35 * time.Millisecond)
	}

	var inputs []inputStruct
	for _, mod := range []uint16{vkLMenu, vkRMenu, vkMenu, vkLShift, vkRShift, vkShift} {
		if isKeyDown(mod) {
			inputs = append(inputs, keyInput(mod, keyeventfKeyUp))
		}
	}
	inputs = append(inputs, pasteChordInputs(pasteChordFor(pasteTargetInfo(targetHWND)))...)

	sent, _, _ := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if int(sent) != len(inputs) {
		return PasteElevated
	}
	return PasteOK
}

// pasteTargetInfo returns the process basename and window class of the target
// window, used to choose a terminal-compatible paste chord.
func pasteTargetInfo(hwnd uintptr) (process, class string) {
	if hwnd == 0 {
		return "", ""
	}
	class = windowClassName(hwnd)
	var pid uint32
	if _, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid))); pid != 0 {
		process = processBaseName(pid)
	}
	return process, class
}

func pasteChordInputs(chord pasteChord) []inputStruct {
	switch chord {
	case pasteCtrlShiftV:
		return []inputStruct{
			keyInput(vkControl, 0),
			keyInput(vkShift, 0),
			keyInput(vkV, 0),
			keyInput(vkV, keyeventfKeyUp),
			keyInput(vkShift, keyeventfKeyUp),
			keyInput(vkControl, keyeventfKeyUp),
		}
	case pasteShiftInsert:
		return []inputStruct{
			keyInput(vkShift, 0),
			keyInput(vkInsert, 0),
			keyInput(vkInsert, keyeventfKeyUp),
			keyInput(vkShift, keyeventfKeyUp),
		}
	default:
		return []inputStruct{
			keyInput(vkControl, 0),
			keyInput(vkV, 0),
			keyInput(vkV, keyeventfKeyUp),
			keyInput(vkControl, keyeventfKeyUp),
		}
	}
}

func isKeyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return (r & 0x8000) != 0
}

func keyInput(vk uint16, flags uint32) inputStruct {
	return inputStruct{
		typ: inputKeyboard,
		ki: keybdInput{
			wVk:     vk,
			dwFlags: flags,
		},
	}
}

func isWindowElevated(hwnd uintptr) bool {
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(processQueryLim, false, pid)
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)

	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer token.Close()
	return token.IsElevated() && !currentProcessElevated()
}

var (
	selfElevOnce sync.Once
	selfElevated bool
)

func currentProcessElevated() bool {
	selfElevOnce.Do(func() {
		var token windows.Token
		if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err == nil {
			defer token.Close()
			selfElevated = token.IsElevated()
		}
	})
	return selfElevated
}
