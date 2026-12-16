package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStagedFileChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.exe")
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := launch(dir, path, []string{"--quiet"}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected a staging hash failure, got %v", err)
	}
}
