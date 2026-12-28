package app

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/png"
	"sync"

	liteicons "github.com/11ximi/lite-ui/icons"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

//go:embed icon.png
var windowIconPNG []byte

//go:embed tray.png
var trayIconPNG []byte

//go:embed tray_paused.png
var trayPausedPNG []byte

var (
	registerIconsOnce sync.Once
	brandIconOnce     sync.Once
	brandIconImg      ui.ImageSource
)

// RegisterIcons adds Lite Clip's domain-specific 24x24 stroke icons into
// lite-ui/icons without polluting the shared core icon set.
func RegisterIcons() {
	registerIconsOnce.Do(func() {
		liteicons.RegisterAll(map[string]string{
			"clipboard":  `<rect x="8" y="2" width="8" height="4" rx="1.5"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><path d="M9 11h6M9 15h4"/>`,
			"pin":        `<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`,
			"image":      `<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/>`,
			"link":       `<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`,
			"copy":       `<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`,
			"pause":      `<rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/>`,
			"shield":     `<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`,
			"keyboard":   `<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M6 8h.01M10 8h.01M14 8h.01M18 8h.01M8 12h.01M12 12h.01M16 12h.01M7 16h10"/>`,
			"braces":     `<path d="M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5c0 1.1.9 2 2 2h1"/><path d="M16 21h1a2 2 0 0 0 2-2v-5c0-1.1.9-2 2-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1"/>`,
			"wrap-text":  `<line x1="3" y1="6" x2="21" y2="6"/><path d="M3 12h15a3 3 0 1 1 0 6h-4"/><polyline points="16 16 14 18 16 20"/><line x1="3" y1="18" x2="10" y2="18"/>`,
			"eye":        `<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/>`,
			"arrow-left": `<line x1="19" y1="12" x2="5" y2="12"/><polyline points="12 19 5 12 12 5"/>`,
			"lock":       `<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>`,
			"unlock":     `<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 7.6-1.7"/>`,
		})
	})
}

// TrayIcon returns the crisp 64x64 Lite-family PNG icon for the system tray.
func TrayIcon() []byte { return trayIconPNG }

// TrayIconPaused returns the desaturated 64x64 paused tray PNG icon.
func TrayIconPaused() []byte { return trayPausedPNG }

// WindowIcon returns the 256x256 Lite-family PNG icon for windows and setup wizard.
func WindowIcon() []byte { return windowIconPNG }

// BrandIcon decodes and caches the 64x64 tray PNG for 18x18 titlebar chrome
// (16x lower mipmap memory than decoding the 256x256 window icon).
func BrandIcon() ui.ImageSource {
	brandIconOnce.Do(func() {
		if src, err := ui.DecodeImage(trayIconPNG); err == nil {
			brandIconImg = src
		}
	})
	return brandIconImg
}

// RenderWindowsICO encodes a multi-resolution Windows .ico (16/24/32 from the
// optically bold small icon + 48/64/256 from the full-detail icon) suitable for
// embedding via mygo.json windows.icon.
func RenderWindowsICO() []byte {
	smallSrc, err1 := png.Decode(bytes.NewReader(trayIconPNG))
	fullSrc, err2 := png.Decode(bytes.NewReader(windowIconPNG))
	if err1 != nil || err2 != nil {
		return nil
	}
	type spec struct {
		size int
		src  image.Image
		raw  []byte
	}
	specs := []spec{
		{16, smallSrc, nil},
		{24, smallSrc, nil},
		{32, smallSrc, nil},
		{48, fullSrc, nil},
		{64, fullSrc, nil},
		{256, fullSrc, windowIconPNG},
	}
	frames := make([][]byte, len(specs))
	for i, sp := range specs {
		if sp.raw != nil {
			frames[i] = sp.raw
			continue
		}
		frames[i] = resizePNG(sp.src, sp.size)
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(specs)))
	offset := uint32(6 + 16*len(specs))
	for i, sp := range specs {
		dim := uint8(sp.size)
		if sp.size >= 256 {
			dim = 0
		}
		out.WriteByte(dim)
		out.WriteByte(dim)
		out.WriteByte(0)
		out.WriteByte(0)
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(frames[i])))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(frames[i]))
	}
	for _, fr := range frames {
		out.Write(fr)
	}
	return out.Bytes()
}

func resizePNG(src image.Image, size int) []byte {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	_ = png.Encode(&buf, dst)
	return buf.Bytes()
}
