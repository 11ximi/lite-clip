//go:build !windows

package winclip

// ClipboardSequenceNumber returns 0 outside Windows.
func ClipboardSequenceNumber() uint32 { return 0 }

// CaptureForeground is a no-op outside Windows.
func CaptureForeground() ForegroundInfo {
	return ForegroundInfo{}
}

// ClipboardIsPrivate always returns false outside Windows.
func ClipboardIsPrivate() bool {
	return false
}

// RestoreAndPaste reports PasteUnsupported outside Windows.
func RestoreAndPaste(uintptr) PasteResult {
	return PasteUnsupported
}
