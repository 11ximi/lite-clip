package clip

import (
	"strings"
	"unicode"
)

// IsBorderNoise reports whether text looks like a dragged UI border or divider
// line rather than copied content: only border/separator characters, with at
// least one repeated character (e.g. "-------", "=======", "────────",
// "|---|---|" or "┌──────┐").
func IsBorderNoise(text string) bool {
	s := strings.TrimSpace(text)
	if s == "" {
		return false
	}
	runes := []rune(s)
	if len(runes) > 512 {
		return false
	}
	counts := make(map[rune]int, 8)
	visible, maxCount := 0, 0
	for _, r := range runes {
		if unicode.IsSpace(r) {
			continue
		}
		if !isBorderRune(r) {
			return false
		}
		visible++
		counts[r]++
		if counts[r] > maxCount {
			maxCount = counts[r]
		}
	}
	return visible > 0 && maxCount >= 3
}

func isBorderRune(r rune) bool {
	if r >= 0x2500 && r <= 0x259F { // box drawing + block elements
		return true
	}
	switch r {
	case '-', '_', '=', '~', '*', '+', '|', '/', '\\', '.', ':', '#', '—', '–', '·', '•':
		return true
	}
	return false
}
