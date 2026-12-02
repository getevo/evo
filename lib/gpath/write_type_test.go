package gpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteBadTypeKeepsFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(p, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Write(p, 123); err == nil {
		t.Fatal("expected error for int content")
	}
	if b, _ := os.ReadFile(p); string(b) != "keep" {
		t.Fatalf("file was changed: %q", b)
	}
}
