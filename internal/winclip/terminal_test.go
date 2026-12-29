package winclip

import "testing"

func TestPasteChordForTerminals(t *testing.T) {
	cases := []struct {
		proc, class string
		want        pasteChord
	}{
		{"WindowsTerminal.exe", "CASCADIA_HOSTING_WINDOW_CLASS", pasteCtrlShiftV},
		{"", "CASCADIA_HOSTING_WINDOW_CLASS", pasteCtrlShiftV},
		{"conhost.exe", "ConsoleWindowClass", pasteShiftInsert},
		{"wsl.exe", "ConsoleWindowClass", pasteShiftInsert},
		{"cmd.exe", "ConsoleWindowClass", pasteShiftInsert},
		{"mintty.exe", "mintty", pasteShiftInsert},
		{"alacritty.exe", "Alacritty", pasteShiftInsert},
		{"wezterm-gui.exe", "org.wezfurlong.wezterm", pasteShiftInsert},
		{"putty.exe", "PuTTY", pasteShiftInsert},
		{"tern.exe", "StencilWindow", pasteShiftInsert},
		{"", "StencilWindow", pasteShiftInsert},
		{"Code.exe", "Chrome_WidgetWin_1", pasteCtrlV},
		{"chrome.exe", "Chrome_WidgetWin_1", pasteCtrlV},
		{"", "", pasteCtrlV},
	}
	for _, c := range cases {
		if got := pasteChordFor(c.proc, c.class); got != c.want {
			t.Errorf("pasteChordFor(%q, %q) = %v, want %v", c.proc, c.class, got, c.want)
		}
	}
}
