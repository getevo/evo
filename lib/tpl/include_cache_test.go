package tpl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIncludeUsesFileCache(t *testing.T) {
	ClearCache()
	path := filepath.Join(t.TempDir(), "inc.html")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `<? include($p) ?>`
	for i := 0; i < 2; i++ {
		if got := RenderText(src, map[string]any{"p": path}); got != "hi" {
			t.Fatalf("render %d = %q, want %q", i, got, "hi")
		}
	}
	fileCache.mu.RLock()
	_, ok := fileCache.store[path]
	fileCache.mu.RUnlock()
	if !ok {
		t.Fatal("included file was not compiled through the file cache")
	}
}

func BenchmarkInclude(b *testing.B) {
	ClearCache()
	path := filepath.Join(b.TempDir(), "inc.html")
	body := ""
	for i := 0; i < 50; i++ {
		body += "<p><? if ($x > 1) { ?>$x<? } ?></p>\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		b.Fatal(err)
	}
	params := map[string]any{"p": path, "x": 2}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		RenderText(`<? include($p) ?>`, params)
	}
}
