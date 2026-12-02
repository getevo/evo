package stract

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImportNotOnFirstLine(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("child.conf", "color red\n")
	write("main.conf", "size big\n@import child.conf\n")

	ctx, err := OpenAndParse(filepath.Join(dir, "main.conf"))
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, v := range ctx.VaryDict {
		keys[v.Key] = true
	}
	if !keys["size"] || !keys["color"] {
		t.Fatalf("want size and color, got %+v", ctx.VaryDict)
	}
	if keys["child.conf"] {
		t.Fatalf("import path leaked as a key: %+v", ctx.VaryDict)
	}
}

func TestImportMissingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.conf")
	if err := os.WriteFile(path, []byte("a b\n@import\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenAndParse(path); err == nil {
		t.Fatal("want error for @import without a path")
	}
}

func parseWithTimeout(t *testing.T, path string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := OpenAndParse(path)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("OpenAndParse did not return: import cycle not detected")
		return nil
	}
}

func TestImportCycle(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("self.conf", "a b\n@import self.conf\n")
	write("x.conf", "a b\n@import y.conf\n")
	write("y.conf", "c d\n@import ./x.conf\n")
	for _, f := range []string{"self.conf", "x.conf"} {
		if err := parseWithTimeout(t, filepath.Join(dir, f)); err == nil {
			t.Fatalf("%s: want import cycle error", f)
		}
	}
}

func TestImportSameFileTwice(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("common.conf", "color red\n")
	write("a.conf", "@import common.conf\n")
	write("main.conf", "size big\n@import common.conf\n@import a.conf\n")
	if err := parseWithTimeout(t, filepath.Join(dir, "main.conf")); err != nil {
		t.Fatal(err)
	}
}
