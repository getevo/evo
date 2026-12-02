package gpath

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestIsFileExistBadPath(t *testing.T) {
	if IsFileExist("a\x00b") {
		t.Error("IsFileExist on invalid path = true")
	}
	if IsFileExist("") {
		t.Error(`IsFileExist("") = true`)
	}
}

func TestParentEdgeCases(t *testing.T) {
	cases := map[string]string{
		"":       "",
		"/":      "",
		"\\":     "",
		"a":      "",
		"a/b":    "a",
		"/a/b/c": "a/b",
		`C:\x\y`: "C:/x",
	}
	for in, want := range cases {
		if got := Parent(in); got != want {
			t.Errorf("Parent(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFileConcurrentAccess exercises the timeout goroutine together with the
// file methods. Run with -race to detect unsynchronized access.
func TestFileConcurrentAccess(t *testing.T) {
	f, err := Open(filepath.Join(t.TempDir(), "race.file"))
	if err != nil {
		t.Fatal(err)
	}
	f.SetTimeout(time.Millisecond)
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				_ = f.WriteString("hello")
				_, _ = f.ReadAllString()
				_ = f.AppendString("x")
				time.Sleep(time.Millisecond)
			}
		}()
	}
	wg.Wait()
	f.Close()
}
