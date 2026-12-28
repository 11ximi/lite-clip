// Package clip implements Lite Clip's pure-Go clipboard history model,
// secret/kind classification, developer text transforms, search/filtering,
// TTL retention, and atomic disk persistence.
package clip

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	kittheme "github.com/11ximi/lite-kit/theme"
)

// Kind classifies a clipboard entry for icons, filtering, and preview rendering.
type Kind string

const (
	KindText  Kind = "text"
	KindLink  Kind = "link"
	KindColor Kind = "color"
	KindImage Kind = "image"
	KindFiles Kind = "files"
)

// FilterKind selects the active category chip in the clipboard panel.
type FilterKind string

const (
	FilterAll    FilterKind = "all"
	FilterPinned FilterKind = "pinned"
	FilterText   FilterKind = "text"
	FilterImage  FilterKind = "image"
	FilterLink   FilterKind = "link"
	FilterFiles  FilterKind = "files"
)

const (
	// MaxTextBytes caps stored text length per entry to protect memory and disk.
	MaxTextBytes = 2 << 20
	// MaxHTMLBytes caps stored rich HTML payload per entry (256 KiB).
	MaxHTMLBytes = 256 << 10
	// MaxImageBytes caps stored PNG payload size per entry (24 MiB).
	MaxImageBytes = 24 << 20
	// MaxFilesPerEntry caps stored file paths in a single Explorer copy.
	MaxFilesPerEntry = 500
	// MaxImportBytes caps JSON backup import size (10 MiB).
	MaxImportBytes = 10 << 20
)

// Entry represents a single persisted clipboard history item.
type Entry struct {
	ID          string    `json:"id"`
	Kind        Kind      `json:"kind"`
	Hash        string    `json:"hash"`
	Text        string    `json:"text,omitempty"`
	HTML        string    `json:"html,omitempty"`
	Files       []string  `json:"files,omitempty"`
	ImageFile   string    `json:"imageFile,omitempty"`
	ImageWidth  int       `json:"imageWidth,omitempty"`
	ImageHeight int       `json:"imageHeight,omitempty"`
	ImageBytes  int64     `json:"imageBytes,omitempty"`
	ColorHex    string    `json:"colorHex,omitempty"`
	SourceApp   string    `json:"sourceApp,omitempty"`
	Alias       string    `json:"alias,omitempty"`
	Pinned      bool      `json:"pinned,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Summary returns a clean single-line preview string suitable for the list row.
func (e Entry) Summary(maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 96
	}
	switch e.Kind {
	case KindImage:
		return fmt.Sprintf("%dx%d", e.ImageWidth, e.ImageHeight)
	case KindFiles:
		if len(e.Files) == 0 {
			return ""
		}
		return truncateRunes(baseFileName(e.Files[0]), maxRunes)
	}
	collapsed := strings.Join(strings.Fields(e.Text), " ")
	if collapsed == "" {
		collapsed = strings.TrimSpace(e.Text)
	}
	return truncateRunes(collapsed, maxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes-1]) + "…"
}

func baseFileName(p string) string {
	norm := strings.ReplaceAll(strings.TrimRight(strings.TrimSpace(p), `\/`), `\`, "/")
	if norm == "" {
		return p
	}
	return filepath.Base(norm)
}

// LineCount returns the number of lines in a text entry.
func (e Entry) LineCount() int {
	if e.Text == "" {
		return 0
	}
	return strings.Count(e.Text, "\n") + 1
}

// CharCount returns the Unicode rune count of a text entry.
func (e Entry) CharCount() int {
	return utf8.RuneCountInString(e.Text)
}

// FilesAsText joins file paths one per line for plain-text pasting.
func (e Entry) FilesAsText() string {
	return strings.Join(e.Files, "\n")
}

// HashBytes computes the canonical hex SHA-256 hash of data.
func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashText computes the canonical content hash for a text entry, normalizing
// CRLF/CR line endings to LF so Windows clipboard newline normalization never
// produces duplicate entries or breaks self-echo suppression.
func HashText(text string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return HashBytes([]byte("text:" + norm))
}

// HashFiles computes the canonical content hash for a file list entry.
func HashFiles(paths []string) string {
	return HashBytes([]byte("files:" + strings.Join(paths, "\x00")))
}

// ClassifyText inspects text and determines whether it is a hex color, HTTP(S)
// URL, or plain text.
func ClassifyText(text string) (Kind, string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return KindText, ""
	}
	if hexCol := normalizeColorHex(trimmed); hexCol != "" {
		return KindColor, hexCol
	}
	if !strings.ContainsAny(trimmed, " \t") {
		if u, err := url.Parse(trimmed); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return KindLink, ""
		}
	}
	return KindText, ""
}

func normalizeColorHex(s string) string {
	if len(s) == 4 && s[0] == '#' {
		exp := fmt.Sprintf("#%c%c%c%c%c%c", s[1], s[1], s[2], s[2], s[3], s[3])
		return kittheme.NormalizeAccent(exp)
	}
	if len(s) == 7 && s[0] == '#' {
		return kittheme.NormalizeAccent(s)
	}
	return ""
}

// FormatJSON pretty-prints text with 2-space indentation when text is a valid
// JSON object or array. Returns ("", false) for non-JSON or primitive scalars.
func FormatJSON(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) < 2 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return "", false
	}
	if !json.Valid([]byte(trimmed)) {
		return "", false
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(trimmed), "", "  "); err != nil {
		return "", false
	}
	return buf.String(), true
}

// CanFormatJSON reports whether text is valid JSON that would meaningfully
// change when pretty-printed (returns false when already formatted).
func CanFormatJSON(text string) bool {
	pretty, ok := FormatJSON(text)
	if !ok {
		return false
	}
	return pretty != strings.TrimSpace(text)
}

// SingleLine collapses newlines and repeated whitespace into single spaces.
func SingleLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// Trimmed strips leading and trailing whitespace while preserving internal lines.
func Trimmed(text string) string {
	return strings.TrimSpace(text)
}

var (
	secretTokenRe = regexp.MustCompile(`^(?:sk-(?:proj-|ant-|live-|test-)?[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9_]{24,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{20,})$`)
)

// LooksLikeSecret conservatively detects high-confidence API keys or PEM
// private key blocks so sensitive credentials are not stored in history when
// IgnoreSecrets is enabled.
func LooksLikeSecret(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	if strings.Contains(trimmed, "-----BEGIN ") && strings.Contains(trimmed, "PRIVATE KEY-----") {
		return true
	}
	if strings.ContainsAny(trimmed, "\r\n \t") {
		return false
	}
	return secretTokenRe.MatchString(trimmed)
}

// FriendlyAppName turns a Windows executable name into a short readable badge.
func FriendlyAppName(procName string) string {
	p := strings.TrimSpace(procName)
	if p == "" {
		return ""
	}
	base := p
	if i := strings.LastIndexAny(base, `\/`); i >= 0 {
		base = base[i+1:]
	}
	switch strings.ToLower(base) {
	case "code.exe":
		return "VS Code"
	case "cursor.exe":
		return "Cursor"
	case "windsurf.exe":
		return "Windsurf"
	case "zed.exe":
		return "Zed"
	case "windowsterminal.exe":
		return "Terminal"
	case "powershell.exe", "pwsh.exe":
		return "PowerShell"
	case "cmd.exe":
		return "CMD"
	case "chrome.exe":
		return "Chrome"
	case "msedge.exe":
		return "Edge"
	case "firefox.exe":
		return "Firefox"
	case "brave.exe":
		return "Brave"
	case "arc.exe":
		return "Arc"
	case "explorer.exe":
		return "Explorer"
	case "notepad.exe":
		return "Notepad"
	case "wechat.exe", "weixin.exe":
		return "WeChat"
	case "qq.exe":
		return "QQ"
	case "feishu.exe", "lark.exe":
		return "Feishu"
	case "obsidian.exe":
		return "Obsidian"
	case "notion.exe":
		return "Notion"
	case "liteclip.exe":
		return "Lite Clip"
	}
	return strings.TrimSuffix(base, ".exe")
}

// FormatBytes renders a compact human-readable byte size string.
func FormatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
