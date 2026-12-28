package winclip

import (
	"runtime"
	"testing"
)

func TestFallbackOnNonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows fallback test")
	}
	if fg := CaptureForeground(); fg.HWND != 0 || fg.ProcessName != "" {
		t.Fatalf("unexpected non-Windows foreground info: %+v", fg)
	}
	if ClipboardIsPrivate() {
		t.Fatal("expected ClipboardIsPrivate=false on non-Windows")
	}
	if res := RestoreAndPaste(0); res != PasteUnsupported {
		t.Fatalf("expected PasteUnsupported, got %v", res)
	}
}
