package file

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/log"
)

// fakeClock replaces the package clock for the duration of a test.
func fakeClock(t *testing.T, start time.Time) *atomic.Int64 {
	var c atomic.Int64
	c.Store(start.UnixNano())
	old := now
	now = func() time.Time { return time.Unix(0, c.Load()) }
	t.Cleanup(func() { now = old })
	return &c
}

func countLines(t *testing.T, dir string) (total int, files int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		total += strings.Count(string(b), "\n")
		files++
	}
	return
}

func plain(e *log.Entry) string { return e.Message }

func TestRotatesWhenFileNameChanges(t *testing.T) {
	dir := t.TempDir()
	clock := fakeClock(t, time.Date(2026, 1, 2, 10, 59, 30, 0, time.Local))
	f := newFileLogger(Config{Path: dir, FileName: "app-%hh.log", LogFormat: plain})
	defer f.Close()

	f.writeLog(&log.Entry{Message: "before"})
	clock.Store(time.Date(2026, 1, 2, 11, 0, 1, 0, time.Local).UnixNano())
	f.writeLog(&log.Entry{Message: "after"})
	f.Flush()

	b, err := os.ReadFile(filepath.Join(dir, "app-11.log"))
	if err != nil || string(b) != "after\n" {
		t.Fatalf("app-11.log = %q, %v; want \"after\n\"", b, err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, "app-10.log"))
	if string(b) != "before\n" {
		t.Fatalf("app-10.log = %q, want \"before\n\"", b)
	}
}

func TestSizeRotationDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	// fixed clock: all rotations happen in the same second
	fakeClock(t, time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local))
	f := newFileLogger(Config{Path: dir, FileName: "app.log", MaxSize: 5, LogFormat: plain})
	for i := 0; i < 5; i++ {
		f.writeLog(&log.Entry{Message: "line"})
	}
	f.Close()
	if total, files := countLines(t, dir); total != 5 {
		t.Fatalf("found %d lines in %d files, want 5 lines (rotated files overwritten)", total, files)
	}
}

func TestSizeRotationAcrossDays(t *testing.T) {
	dir := t.TempDir()
	clock := fakeClock(t, time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local))
	f := newFileLogger(Config{Path: dir, FileName: "app.log", MaxSize: 5, LogFormat: plain})
	f.writeLog(&log.Entry{Message: "day1"})
	// same time of day, next day
	clock.Store(time.Date(2026, 1, 3, 10, 0, 0, 0, time.Local).UnixNano())
	f.writeLog(&log.Entry{Message: "day2"})
	f.Close()
	if total, _ := countLines(t, dir); total != 2 {
		t.Fatalf("found %d lines, want 2", total)
	}
}

func TestCloseTwiceAndWriteAfterClose(t *testing.T) {
	dir := t.TempDir()
	f := newFileLogger(Config{Path: dir, FileName: "app.log", LogFormat: plain})
	f.writeLog(&log.Entry{Message: "a"})
	f.Close()
	f.writeLog(&log.Entry{Message: "b"}) // must not panic or write
	f.Flush()
	f.Close() // must not panic
	b, _ := os.ReadFile(filepath.Join(dir, "app.log"))
	if string(b) != "a\n" {
		t.Fatalf("app.log = %q, want \"a\n\"", b)
	}
}

func TestCleanupOnStart(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "app-2020-01-01.log")
	os.WriteFile(old, []byte("x\n"), 0644)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)

	f := newFileLogger(Config{Path: dir, FileName: "app-%y-%m-%d.log", Expiration: time.Hour, LogFormat: plain})
	defer f.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(old); os.IsNotExist(err) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expired log file was not removed on start")
}

func TestConcurrentWriteRotateCleanup(t *testing.T) {
	dir := t.TempDir()
	clock := fakeClock(t, time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local))
	f := newFileLogger(Config{Path: dir, FileName: "app-%mm.log", MaxSize: 64, Expiration: time.Hour, LogFormat: plain})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				f.writeLog(&log.Entry{Message: "concurrent line"})
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			clock.Add(int64(time.Minute))
			f.rotateLog()
		}
	}()
	wg.Wait()
	f.Close()
	if total, _ := countLines(t, dir); total != 800 {
		t.Fatalf("found %d lines, want 800", total)
	}
}
