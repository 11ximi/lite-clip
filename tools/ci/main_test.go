package main

import "testing"

func TestCIVersionAndNotes(t *testing.T) {
	if err := run([]string{"version"}); err != nil {
		t.Fatalf("version check failed: %v", err)
	}
	if err := run([]string{"notes"}); err != nil {
		t.Fatalf("notes check failed: %v", err)
	}
}
