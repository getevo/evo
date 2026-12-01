package gpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteOverwritesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	if err := Write(path, "a longer first value"); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("second")); err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "second" {
		t.Fatalf("got %q, want %q", b, "second")
	}
}
