package clip

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ximi/lite-kit/atomicfile"
)

var entryIDSeq atomic.Uint64

func newEntryID() string {
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	seq := entryIDSeq.Add(1)
	return fmt.Sprintf("%x-%s", seq, hex.EncodeToString(rnd[:]))
}

const (
	historyFileName = "history.json"
	imagesDirName   = "images"
	historyMaxBytes = 64 << 20
)

type persistedHistory struct {
	Version    int       `json:"version"`
	ExportedAt time.Time `json:"exportedAt,omitempty"`
	Items      []Entry   `json:"items"`
}

// StoreStats reports local history counts and disk usage for Privacy & Storage.
type StoreStats struct {
	Total      int
	Pinned     int
	Images     int
	ImageBytes int64
}

// Store manages Lite Clip's local clipboard history and deduplicated on-disk
// PNG images. Every method is safe for concurrent use.
type Store struct {
	mu            sync.RWMutex
	dir           string
	maxItems      int
	retentionDays int
	items         []Entry
	now           func() time.Time
}

// NewStore creates a Store backed by dir (empty dir runs in-memory for tests/demo).
func NewStore(dir string, maxItems int) *Store {
	if maxItems <= 0 {
		maxItems = 500
	}
	return &Store{
		dir:      strings.TrimSpace(dir),
		maxItems: maxItems,
		now:      time.Now,
	}
}

// Load reads persisted history from disk, ignoring missing files and backing up
// corrupt files automatically.
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		return nil
	}
	path := filepath.Join(s.dir, historyFileName)
	data, err := atomicfile.ReadLimited(path, historyMaxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var payload persistedHistory
	if err := json.Unmarshal(data, &payload); err != nil {
		_, _ = atomicfile.BackupCorrupt(path)
		return err
	}
	valid := make([]Entry, 0, len(payload.Items))
	seenIDs := make(map[string]bool, len(payload.Items))
	for _, it := range payload.Items {
		if it.Hash == "" {
			continue
		}
		if it.ID == "" || seenIDs[it.ID] {
			it.ID = newEntryID()
		}
		seenIDs[it.ID] = true
		if it.Kind == KindImage && it.ImageFile != "" {
			imgPath := filepath.Join(s.dir, imagesDirName, filepath.Base(it.ImageFile))
			if _, statErr := os.Stat(imgPath); statErr != nil {
				continue
			}
		}
		if it.Kind == KindFiles && len(it.Files) == 0 {
			continue
		}
		valid = append(valid, it)
	}
	s.items = valid
	removed := s.pruneAndTrimLocked()
	if len(removed) > 0 {
		_ = s.saveLocked()
		go s.cleanupImages(removed)
	}
	return nil
}

// SetMaxItems updates the unpinned retention cap and trims excess entries.
func (s *Store) SetMaxItems(limit int) error {
	if limit < 50 {
		limit = 50
	}
	s.mu.Lock()
	s.maxItems = limit
	removed := s.pruneAndTrimLocked()
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return err
}

// SetRetentionDays updates the unpinned TTL in days (0 disables expiry) and prunes immediately.
func (s *Store) SetRetentionDays(days int) error {
	if days < 0 {
		days = 0
	}
	s.mu.Lock()
	s.retentionDays = days
	removed := s.pruneAndTrimLocked()
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return err
}

// PruneExpired drops expired unpinned entries according to retentionDays.
func (s *Store) PruneExpired() (int, error) {
	s.mu.Lock()
	removed := s.pruneAndTrimLocked()
	var err error
	if len(removed) > 0 {
		err = s.saveLocked()
	}
	s.mu.Unlock()
	s.cleanupImages(removed)
	return len(removed), err
}

// Count returns total stored entries.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}

// Stats returns aggregate counts and image byte usage.
func (s *Store) Stats() StoreStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := StoreStats{Total: len(s.items)}
	for _, e := range s.items {
		if e.Pinned {
			st.Pinned++
		}
		if e.Kind == KindImage {
			st.Images++
			st.ImageBytes += e.ImageBytes
		}
	}
	return st
}

// All returns a defensive copy of all entries (most recent first).
func (s *Store) All() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entry, len(s.items))
	copy(out, s.items)
	return out
}

// Filter returns entries matching all whitespace-separated query tokens (AND
// semantics) and the active category filter.
func (s *Store) Filter(query string, category FilterKind) []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	out := make([]Entry, 0, len(s.items))
	for _, e := range s.items {
		if !matchesCategory(e, category) {
			continue
		}
		if len(tokens) > 0 && !matchesAllTokens(e, tokens) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func matchesAllTokens(e Entry, tokens []string) bool {
	for _, tok := range tokens {
		if !matchesQuery(e, tok) {
			return false
		}
	}
	return true
}

func matchesCategory(e Entry, cat FilterKind) bool {
	switch cat {
	case FilterPinned:
		return e.Pinned
	case FilterText:
		return e.Kind == KindText || e.Kind == KindColor
	case FilterImage:
		return e.Kind == KindImage
	case FilterLink:
		return e.Kind == KindLink
	case FilterFiles:
		return e.Kind == KindFiles
	default:
		return true
	}
}

func matchesQuery(e Entry, q string) bool {
	if strings.Contains(strings.ToLower(e.Alias), q) {
		return true
	}
	if strings.Contains(strings.ToLower(e.SourceApp), q) {
		return true
	}
	if strings.Contains(strings.ToLower(e.Text), q) {
		return true
	}
	if e.ColorHex != "" && strings.Contains(strings.ToLower(e.ColorHex), q) {
		return true
	}
	if e.Kind == KindImage && strings.Contains("image screenshot png 图片 截图", q) {
		return true
	}
	if e.Kind == KindFiles {
		if strings.Contains("file files folder path 文件 路径", q) {
			return true
		}
		for _, p := range e.Files {
			if strings.Contains(strings.ToLower(p), q) {
				return true
			}
		}
	}
	return false
}

// AddText records a plain text/link/color clipboard copy.
func (s *Store) AddText(text, sourceApp string) (Entry, bool, error) {
	return s.AddTextWithHTML(text, "", sourceApp)
}

// AddTextWithHTML records a text/link/color clipboard copy with an optional rich
// HTML representation, deduplicating by text content hash and promoting existing
// identical entries to the top.
func (s *Store) AddTextWithHTML(text, html, sourceApp string) (Entry, bool, error) {
	if strings.TrimSpace(text) == "" {
		return Entry{}, false, nil
	}
	if len(text) > MaxTextBytes {
		return Entry{}, false, nil
	}
	if len(html) > MaxHTMLBytes {
		html = ""
	}
	hash := HashText(text)
	kind, colorHex := ClassifyText(text)
	now := s.now()
	src := FriendlyAppName(sourceApp)

	s.mu.Lock()
	if idx := s.indexByHashLocked(hash); idx >= 0 {
		e := s.items[idx]
		e.UpdatedAt = now
		if src != "" {
			e.SourceApp = src
		}
		if html != "" {
			e.HTML = html
		}
		s.items = append(s.items[:idx], s.items[idx+1:]...)
		s.items = append([]Entry{e}, s.items...)
		err := s.saveLocked()
		s.mu.Unlock()
		return e, true, err
	}

	e := Entry{
		ID:        newEntryID(),
		Kind:      kind,
		Hash:      hash,
		Text:      text,
		HTML:      html,
		ColorHex:  colorHex,
		SourceApp: src,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.items = append([]Entry{e}, s.items...)
	removed := s.pruneAndTrimLocked()
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return e, true, err
}

// AddFiles records a file-list clipboard copy (e.g. from Windows Explorer).
func (s *Store) AddFiles(paths []string, sourceApp string) (Entry, bool, error) {
	cleaned := make([]string, 0, min(len(paths), MaxFilesPerEntry))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		cleaned = append(cleaned, p)
		if len(cleaned) >= MaxFilesPerEntry {
			break
		}
	}
	if len(cleaned) == 0 {
		return Entry{}, false, nil
	}

	hash := HashFiles(cleaned)
	now := s.now()
	src := FriendlyAppName(sourceApp)

	s.mu.Lock()
	if idx := s.indexByHashLocked(hash); idx >= 0 {
		e := s.items[idx]
		e.UpdatedAt = now
		if src != "" {
			e.SourceApp = src
		}
		s.items = append(s.items[:idx], s.items[idx+1:]...)
		s.items = append([]Entry{e}, s.items...)
		err := s.saveLocked()
		s.mu.Unlock()
		return e, true, err
	}

	e := Entry{
		ID:        newEntryID(),
		Kind:      KindFiles,
		Hash:      hash,
		Files:     cleaned,
		Text:      strings.Join(cleaned, "\n"),
		SourceApp: src,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.items = append([]Entry{e}, s.items...)
	removed := s.pruneAndTrimLocked()
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return e, true, err
}

// AddImage decodes/normalizes image bytes to PNG, deduplicates by SHA-256,
// persists the PNG under <dir>/images/<hash>.png, and inserts/promotes the entry.
func (s *Store) AddImage(raw []byte, sourceApp string) (Entry, bool, error) {
	if len(raw) == 0 || len(raw) > MaxImageBytes {
		return Entry{}, false, nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return Entry{}, false, err
	}
	pngBytes := raw
	if format != "png" {
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return Entry{}, false, err
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return Entry{}, false, err
		}
		pngBytes = buf.Bytes()
	}

	hash := HashBytes(pngBytes)
	fileName := hash[:24] + ".png"
	now := s.now()
	src := FriendlyAppName(sourceApp)

	if s.dir != "" {
		imgPath := filepath.Join(s.dir, imagesDirName, fileName)
		if _, statErr := os.Stat(imgPath); os.IsNotExist(statErr) {
			if err := atomicfile.WriteFile(imgPath, pngBytes, 0o600); err != nil {
				return Entry{}, false, err
			}
		}
	}

	s.mu.Lock()
	if idx := s.indexByHashLocked(hash); idx >= 0 {
		e := s.items[idx]
		e.UpdatedAt = now
		if src != "" {
			e.SourceApp = src
		}
		s.items = append(s.items[:idx], s.items[idx+1:]...)
		s.items = append([]Entry{e}, s.items...)
		err := s.saveLocked()
		s.mu.Unlock()
		return e, true, err
	}

	e := Entry{
		ID:          newEntryID(),
		Kind:        KindImage,
		Hash:        hash,
		ImageFile:   fileName,
		ImageWidth:  cfg.Width,
		ImageHeight: cfg.Height,
		ImageBytes:  int64(len(pngBytes)),
		SourceApp:   src,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.items = append([]Entry{e}, s.items...)
	removed := s.pruneAndTrimLocked()
	err = s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return e, true, err
}

// UpdateText edits an existing text/link/color entry in place, updating its
// classification, hash, and timestamp while deduplicating any colliding
// unpinned entry so IDs and hashes stay unique.
func (s *Store) UpdateText(id, newText string) (Entry, bool, error) {
	if strings.TrimSpace(newText) == "" || len(newText) > MaxTextBytes {
		return Entry{}, false, nil
	}
	s.mu.Lock()
	idx := s.indexByIDLocked(id)
	if idx < 0 || s.items[idx].Kind == KindImage || s.items[idx].Kind == KindFiles {
		s.mu.Unlock()
		return Entry{}, false, nil
	}
	kind, colorHex := ClassifyText(newText)
	newHash := HashText(newText)
	s.items[idx].Text = newText
	s.items[idx].HTML = ""
	s.items[idx].Kind = kind
	s.items[idx].ColorHex = colorHex
	s.items[idx].Hash = newHash
	s.items[idx].UpdatedAt = s.now()
	updated := s.items[idx]

	// Drop any other entry that now has an identical content hash.
	for i := len(s.items) - 1; i >= 0; i-- {
		if i != idx && s.items[i].Hash == newHash {
			if s.items[i].Pinned && !updated.Pinned {
				s.items[idx].Pinned = true
				updated.Pinned = true
			}
			if s.items[i].Alias != "" && updated.Alias == "" {
				s.items[idx].Alias = s.items[i].Alias
				updated.Alias = s.items[i].Alias
			}
			s.items = append(s.items[:i], s.items[i+1:]...)
			if i < idx {
				idx--
			}
		}
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return updated, true, err
}

// Restore reinserts a previously deleted entry (and optional PNG bytes) at
// approxIndex for instant Undo Delete recovery.
func (s *Store) Restore(e Entry, imgBytes []byte, approxIndex int) error {
	if e.ID == "" {
		e.ID = newEntryID()
	}
	if e.Kind == KindImage && len(imgBytes) > 0 && s.dir != "" && e.ImageFile != "" {
		imgPath := filepath.Join(s.dir, imagesDirName, filepath.Base(e.ImageFile))
		if err := atomicfile.WriteFile(imgPath, imgBytes, 0o600); err != nil {
			return err
		}
	}
	s.mu.Lock()
	if s.indexByIDLocked(e.ID) >= 0 {
		s.mu.Unlock()
		return nil
	}
	if approxIndex < 0 {
		approxIndex = 0
	}
	if approxIndex > len(s.items) {
		approxIndex = len(s.items)
	}
	s.items = append(s.items, Entry{})
	copy(s.items[approxIndex+1:], s.items[approxIndex:])
	s.items[approxIndex] = e
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// ReadImageBytes loads the persisted PNG bytes for an image entry.
func (s *Store) ReadImageBytes(e Entry) ([]byte, error) {
	if e.Kind != KindImage || e.ImageFile == "" || s.dir == "" {
		return nil, os.ErrNotExist
	}
	return atomicfile.ReadLimited(filepath.Join(s.dir, imagesDirName, filepath.Base(e.ImageFile)), MaxImageBytes)
}

// ImagePath returns the absolute on-disk path for an image entry, if backed by disk.
func (s *Store) ImagePath(e Entry) string {
	if e.Kind != KindImage || e.ImageFile == "" || s.dir == "" {
		return ""
	}
	return filepath.Join(s.dir, imagesDirName, filepath.Base(e.ImageFile))
}

// Get returns the entry with id, if present.
func (s *Store) Get(id string) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.items {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// TogglePin flips the Pinned flag for id and returns the updated entry.
func (s *Store) TogglePin(id string) (Entry, bool, error) {
	s.mu.Lock()
	idx := s.indexByIDLocked(id)
	if idx < 0 {
		s.mu.Unlock()
		return Entry{}, false, nil
	}
	s.items[idx].Pinned = !s.items[idx].Pinned
	updated := s.items[idx]
	err := s.saveLocked()
	s.mu.Unlock()
	return updated, true, err
}

// SetAlias updates the searchable alias for id (and auto-pins when non-empty).
func (s *Store) SetAlias(id, alias string) (Entry, bool, error) {
	s.mu.Lock()
	idx := s.indexByIDLocked(id)
	if idx < 0 {
		s.mu.Unlock()
		return Entry{}, false, nil
	}
	trimmed := strings.TrimSpace(alias)
	s.items[idx].Alias = trimmed
	if trimmed != "" {
		s.items[idx].Pinned = true
	}
	updated := s.items[idx]
	err := s.saveLocked()
	s.mu.Unlock()
	return updated, true, err
}

// Touch promotes id to the top of history (e.g. after pasting it again).
func (s *Store) Touch(id string) error {
	s.mu.Lock()
	idx := s.indexByIDLocked(id)
	if idx < 0 {
		s.mu.Unlock()
		return nil
	}
	e := s.items[idx]
	e.UpdatedAt = s.now()
	s.items = append(s.items[:idx], s.items[idx+1:]...)
	s.items = append([]Entry{e}, s.items...)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// Delete removes id from history and deletes any unreferenced image file.
func (s *Store) Delete(id string) (bool, error) {
	s.mu.Lock()
	idx := s.indexByIDLocked(id)
	if idx < 0 {
		s.mu.Unlock()
		return false, nil
	}
	removed := []Entry{s.items[idx]}
	s.items = append(s.items[:idx], s.items[idx+1:]...)
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return true, err
}

// ClearUnpinned removes every non-pinned entry while keeping pinned snippets intact.
func (s *Store) ClearUnpinned() (int, error) {
	s.mu.Lock()
	kept := make([]Entry, 0, len(s.items))
	var removed []Entry
	for _, e := range s.items {
		if e.Pinned {
			kept = append(kept, e)
		} else {
			removed = append(removed, e)
		}
	}
	s.items = kept
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return len(removed), err
}

// ExportPinnedJSON serializes all pinned non-image snippets as portable JSON.
func (s *Store) ExportPinnedJSON() ([]byte, error) {
	s.mu.RLock()
	pinned := make([]Entry, 0)
	for _, e := range s.items {
		if e.Pinned && e.Kind != KindImage {
			pinned = append(pinned, e)
		}
	}
	s.mu.RUnlock()
	out, err := json.MarshalIndent(persistedHistory{
		Version:    1,
		ExportedAt: s.now().UTC(),
		Items:      pinned,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// ImportJSON imports non-image clipboard snippets from a JSON backup without
// duplicating existing hashes.
func (s *Store) ImportJSON(data []byte) (int, error) {
	if len(data) == 0 || len(data) > MaxImportBytes {
		return 0, fmt.Errorf("backup size out of bounds")
	}
	var payload persistedHistory
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, err
	}
	now := s.now()
	s.mu.Lock()
	imported := 0
	for _, raw := range payload.Items {
		if raw.Kind == KindImage {
			continue
		}
		var e Entry
		if raw.Kind == KindFiles && len(raw.Files) > 0 {
			hash := HashFiles(raw.Files)
			if s.indexByHashLocked(hash) >= 0 {
				continue
			}
			e = Entry{
				ID:        newEntryID(),
				Kind:      KindFiles,
				Hash:      hash,
				Files:     slices.Clone(raw.Files),
				Text:      strings.Join(raw.Files, "\n"),
				SourceApp: raw.SourceApp,
				Alias:     strings.TrimSpace(raw.Alias),
				Pinned:    raw.Pinned || strings.TrimSpace(raw.Alias) != "",
				CreatedAt: nonZeroTime(raw.CreatedAt, now),
				UpdatedAt: nonZeroTime(raw.UpdatedAt, now),
			}
		} else {
			if strings.TrimSpace(raw.Text) == "" || len(raw.Text) > MaxTextBytes {
				continue
			}
			hash := HashText(raw.Text)
			if s.indexByHashLocked(hash) >= 0 {
				continue
			}
			kind, colorHex := ClassifyText(raw.Text)
			e = Entry{
				ID:        newEntryID(),
				Kind:      kind,
				Hash:      hash,
				Text:      raw.Text,
				ColorHex:  colorHex,
				SourceApp: raw.SourceApp,
				Alias:     strings.TrimSpace(raw.Alias),
				Pinned:    raw.Pinned || strings.TrimSpace(raw.Alias) != "",
				CreatedAt: nonZeroTime(raw.CreatedAt, now),
				UpdatedAt: nonZeroTime(raw.UpdatedAt, now),
			}
		}
		s.items = append(s.items, e)
		imported++
	}
	removed := s.pruneAndTrimLocked()
	err := s.saveLocked()
	s.mu.Unlock()
	s.cleanupImages(removed)
	return imported, err
}

func nonZeroTime(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t
}

func (s *Store) indexByHashLocked(hash string) int {
	for i := range s.items {
		if s.items[i].Hash == hash {
			return i
		}
	}
	return -1
}

func (s *Store) indexByIDLocked(id string) int {
	for i := range s.items {
		if s.items[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) pruneAndTrimLocked() []Entry {
	var removed []Entry
	if s.retentionDays > 0 {
		cutoff := s.now().Add(-time.Duration(s.retentionDays) * 24 * time.Hour)
		kept := make([]Entry, 0, len(s.items))
		for _, e := range s.items {
			if !e.Pinned && !e.UpdatedAt.IsZero() && e.UpdatedAt.Before(cutoff) {
				removed = append(removed, e)
				continue
			}
			kept = append(kept, e)
		}
		s.items = kept
	}

	unpinned := 0
	for _, e := range s.items {
		if !e.Pinned {
			unpinned++
		}
	}
	if unpinned <= s.maxItems {
		return removed
	}
	toDrop := unpinned - s.maxItems
	kept := make([]Entry, 0, len(s.items)-toDrop)
	for i := len(s.items) - 1; i >= 0; i-- {
		e := s.items[i]
		if !e.Pinned && toDrop > 0 {
			removed = append(removed, e)
			toDrop--
			continue
		}
		kept = append(kept, e)
	}
	slices.Reverse(kept)
	s.items = kept
	return removed
}

func (s *Store) saveLocked() error {
	if s.dir == "" {
		return nil
	}
	return atomicfile.WriteJSON(filepath.Join(s.dir, historyFileName), persistedHistory{
		Version: 1,
		Items:   s.items,
	}, 0o600)
}

func (s *Store) cleanupImages(removed []Entry) {
	if s.dir == "" || len(removed) == 0 {
		return
	}
	s.mu.RLock()
	inUse := make(map[string]bool, len(s.items))
	for _, e := range s.items {
		if e.ImageFile != "" {
			inUse[e.ImageFile] = true
		}
	}
	s.mu.RUnlock()

	for _, e := range removed {
		if e.ImageFile != "" && !inUse[e.ImageFile] {
			_ = os.Remove(filepath.Join(s.dir, imagesDirName, filepath.Base(e.ImageFile)))
		}
	}
}
