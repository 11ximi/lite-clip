package clip

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"
)

func makeTestPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestClassifyAndSecretDetection(t *testing.T) {
	if k, hex := ClassifyText("#5e8bff"); k != KindColor || hex != "#5e8bff" {
		t.Fatalf("expected KindColor, got %v %q", k, hex)
	}
	if k, hex := ClassifyText("#abc"); k != KindColor || hex != "#aabbcc" {
		t.Fatalf("expected shorthand color expansion, got %v %q", k, hex)
	}
	if k, _ := ClassifyText("https://github.com/11ximi/lite-wsl"); k != KindLink {
		t.Fatalf("expected KindLink, got %v", k)
	}
	if k, _ := ClassifyText("hello world"); k != KindText {
		t.Fatalf("expected KindText, got %v", k)
	}

	if !LooksLikeSecret("sk-proj-abcdefghijklmnopqrstuvwxyz123456") {
		t.Fatal("expected OpenAI-style key to be detected as secret")
	}
	if !LooksLikeSecret("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----") {
		t.Fatal("expected PEM private key to be detected as secret")
	}
	if LooksLikeSecret("func main() { fmt.Println(\"hello\") }") {
		t.Fatal("normal code must not be flagged as secret")
	}
}

func TestStorePersistenceDedupPinImageAndTrim(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir, 50)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	st.now = func() time.Time {
		now = now.Add(time.Second)
		return now
	}

	e1, ok, err := st.AddText("SELECT * FROM users;", "Code.exe")
	if err != nil || !ok || e1.SourceApp != "VS Code" {
		t.Fatalf("AddText failed: e=%+v ok=%v err=%v", e1, ok, err)
	}
	e2, _, err := st.AddText("https://usemagpie.ai", "chrome.exe")
	if err != nil || e2.Kind != KindLink {
		t.Fatalf("AddText link failed: e=%+v err=%v", e2, err)
	}

	// Duplicate promotes existing entry to top without increasing count.
	e1Again, _, err := st.AddText("SELECT * FROM users;", "Code.exe")
	if err != nil || e1Again.ID != e1.ID || st.Count() != 2 {
		t.Fatalf("dedup failed: count=%d id=%q", st.Count(), e1Again.ID)
	}

	// Alias auto-pins and makes item searchable by alias.
	if _, ok, err := st.SetAlias(e1.ID, "prod-sql"); err != nil || !ok {
		t.Fatalf("SetAlias failed: ok=%v err=%v", ok, err)
	}
	if hits := st.Filter("prod-sql", FilterPinned); len(hits) != 1 || hits[0].ID != e1.ID {
		t.Fatalf("expected alias search hit, got %+v", hits)
	}

	// Image storage on disk + cleanup on delete.
	imgBytes := makeTestPNG(t, 16, 12, color.RGBA{R: 94, G: 139, B: 255, A: 255})
	eImg, ok, err := st.AddImage(imgBytes, "explorer.exe")
	if err != nil || !ok || eImg.Kind != KindImage || eImg.ImageWidth != 16 || eImg.ImageHeight != 12 {
		t.Fatalf("AddImage failed: e=%+v ok=%v err=%v", eImg, ok, err)
	}
	imgPath := st.ImagePath(eImg)
	if _, err := os.Stat(imgPath); err != nil {
		t.Fatalf("expected persisted image at %s: %v", imgPath, err)
	}

	// Reload in fresh store instance.
	reloaded := NewStore(dir, 50)
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if reloaded.Count() != 3 {
		t.Fatalf("expected 3 reloaded items, got %d", reloaded.Count())
	}

	// ClearUnpinned removes link + image (and cleans orphan image file) but preserves pinned SQL.
	cleared, err := reloaded.ClearUnpinned()
	if err != nil || cleared != 2 || reloaded.Count() != 1 {
		t.Fatalf("ClearUnpinned failed: cleared=%d count=%d err=%v", cleared, reloaded.Count(), err)
	}
	if _, err := os.Stat(imgPath); !os.IsNotExist(err) {
		t.Fatalf("expected unreferenced image %s to be deleted", imgPath)
	}
}

func TestFilesJSONTransformEditTTLAndExportImport(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir, 50)
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	cur := base
	st.now = func() time.Time { return cur }

	// File list entry + dedup + search by filename.
	fe, ok, err := st.AddFiles([]string{`D:\Docs\report.pdf`, `D:\Docs\slides.pptx`, `d:\docs\report.pdf`}, "explorer.exe")
	if err != nil || !ok || fe.Kind != KindFiles || len(fe.Files) != 2 {
		t.Fatalf("AddFiles failed: fe=%+v ok=%v err=%v", fe, ok, err)
	}
	if hits := st.Filter("report.pdf", FilterFiles); len(hits) != 1 || hits[0].ID != fe.ID {
		t.Fatalf("FilterFiles failed: %+v", hits)
	}

	// JSON formatting & SingleLine transforms.
	pretty, ok := FormatJSON(`{"b":2,"a":[1,2]}`)
	if !ok || pretty == `{"b":2,"a":[1,2]}` {
		t.Fatalf("FormatJSON failed: ok=%v got=%q", ok, pretty)
	}
	if _, ok := FormatJSON("plain text"); ok {
		t.Fatal("plain text must not pass FormatJSON")
	}
	if got := SingleLine("hello\n  world\t!"); got != "hello world !" {
		t.Fatalf("unexpected SingleLine: %q", got)
	}

	// UpdateText edits and reclassifies entry.
	te, _, err := st.AddTextWithHTML("old text", "<b>old text</b>", "chrome.exe")
	if err != nil || te.HTML == "" {
		t.Fatalf("AddTextWithHTML failed: %+v %v", te, err)
	}
	edited, ok, err := st.UpdateText(te.ID, "#3b66f5")
	if err != nil || !ok || edited.Kind != KindColor || edited.ColorHex != "#3b66f5" {
		t.Fatalf("UpdateText failed: edited=%+v ok=%v err=%v", edited, ok, err)
	}

	// Pin edited entry, advance clock 10 days, verify TTL prunes only unpinned.
	_, _, _ = st.SetAlias(edited.ID, "brand-blue")
	cur = base.Add(10 * 24 * time.Hour)
	if err := st.SetRetentionDays(7); err != nil {
		t.Fatal(err)
	}
	if st.Count() != 1 {
		t.Fatalf("expected TTL to keep only pinned item, got count=%d", st.Count())
	}

	// Export pinned snippets and import into a fresh store.
	exported, err := st.ExportPinnedJSON()
	if err != nil {
		t.Fatalf("ExportPinnedJSON failed: %v", err)
	}
	fresh := NewStore(t.TempDir(), 50)
	imported, err := fresh.ImportJSON(exported)
	if err != nil || imported != 1 {
		t.Fatalf("ImportJSON failed: imported=%d err=%v", imported, err)
	}
	if fresh.Stats().Pinned != 1 {
		t.Fatalf("expected 1 pinned imported snippet, got %+v", fresh.Stats())
	}
}

func TestUniqueIDsAfterEditMultiWordSearchAndRestore(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir, 50)

	e1, _, _ := st.AddText("GOOS=windows GOARCH=amd64 go build .", "WindowsTerminal.exe")
	// Multi-keyword AND search across non-adjacent tokens.
	if hits := st.Filter("windows build", FilterAll); len(hits) != 1 || hits[0].ID != e1.ID {
		t.Fatalf("expected multi-word AND search hit, got %+v", hits)
	}
	if hits := st.Filter("windows nonexistent", FilterAll); len(hits) != 0 {
		t.Fatalf("expected 0 hits when second token missing, got %+v", hits)
	}

	// Editing e1 and re-copying original text must produce distinct IDs (P0-4).
	_, _, _ = st.UpdateText(e1.ID, "GOOS=linux go build .")
	e2, _, _ := st.AddText("GOOS=windows GOARCH=amd64 go build .", "WindowsTerminal.exe")
	if e1.ID == e2.ID {
		t.Fatalf("expected distinct IDs after edit + re-copy, both got %q", e1.ID)
	}
	// CRLF normalization hashes identically to LF (P0-3).
	if HashText("line1\r\nline2") != HashText("line1\nline2") {
		t.Fatal("expected CRLF and LF to produce identical text hash")
	}

	// Delete and Restore recovers entry cleanly (P1-2).
	if ok, err := st.Delete(e2.ID); err != nil || !ok {
		t.Fatalf("Delete failed: ok=%v err=%v", ok, err)
	}
	if err := st.Restore(e2, nil, 0); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if _, ok := st.Get(e2.ID); !ok {
		t.Fatal("expected restored entry to be present")
	}
}
