package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIVersionAndNotes(t *testing.T) {
	if err := run([]string{"version"}); err != nil {
		t.Fatalf("version check failed: %v", err)
	}
	if err := run([]string{"notes"}); err != nil {
		t.Fatalf("notes check failed: %v", err)
	}
}

func TestBuildOutputBaseOmitsTarget(t *testing.T) {
	root := t.TempDir()
	if got, want := buildOutputBase(root, config{Out: "dist"}), filepath.Join(root, "dist"); got != want {
		t.Fatalf("build output base = %q, want %q", got, want)
	}
}

func TestRunKeepsBuildAliasAndNotesArity(t *testing.T) {
	if err := run([]string{"build"}); err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Fatalf("build alias missing: %v", err)
	}
	if err := run([]string{"notes", "0.1.0", "extra"}); err == nil || !strings.Contains(err.Error(), "at most one") {
		t.Fatalf("notes arity check missing: %v", err)
	}
}

func TestMetadataMatchesTagAndNotes(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mygo.json", `{"name":"LiteClip","slug":"lite-clip","version":"0.2.0","out":"dist"}`)
	write("CHANGELOG.md", "# Changelog\n\n## [0.2.0] - 2026-12-29\n\n### Added\n\n- Tray panel.\n\n## [0.1.1] - 2026-12-28\n\n- Old note.\n")

	cfg, err := metadata(root, func(k string) string {
		switch k {
		case "GITHUB_REF_TYPE":
			return "tag"
		case "GITHUB_REF_NAME":
			return "v0.2.0"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatalf("metadata failed: %v", err)
	}
	if cfg.Version != "0.2.0" {
		t.Fatalf("got version %q, want 0.2.0", cfg.Version)
	}
	notes, err := releaseNotes(filepath.Join(root, "CHANGELOG.md"), "0.2.0")
	if err != nil {
		t.Fatalf("releaseNotes failed: %v", err)
	}
	if !strings.Contains(notes, "Tray panel.") || strings.Contains(notes, "Old note.") {
		t.Fatalf("unexpected notes:\n%s", notes)
	}
	if _, err := metadata(root, func(k string) string {
		switch k {
		case "GITHUB_REF_TYPE":
			return "tag"
		case "GITHUB_REF_NAME":
			return "v0.2.1"
		default:
			return ""
		}
	}); err == nil {
		t.Fatal("expected tag mismatch error")
	}
}
