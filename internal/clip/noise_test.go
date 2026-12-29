package clip

import "testing"

func TestIsBorderNoise(t *testing.T) {
	noise := []string{
		"-----",
		"=====",
		"────────────",
		"┌──────────┐",
		"├───┼───┤",
		"│   │   │",
		"|---|---|",
		"+-----+-----+",
		"###",
		"~~~",
		"......",
		"========\n--------",
		"━━━━━━━━",
	}
	for _, s := range noise {
		if !IsBorderNoise(s) {
			t.Errorf("IsBorderNoise(%q) = false, want true", s)
		}
	}
	content := []string{
		"",
		"   ",
		"--",
		"hello",
		"--- hello ---",
		"path/to/file",
		"a-b-c",
		"sk-1234567890",
		"https://example.com/a---b",
		"123-456-789",
		"好的 ------- 测试",
	}
	for _, s := range content {
		if IsBorderNoise(s) {
			t.Errorf("IsBorderNoise(%q) = true, want false", s)
		}
	}
}
