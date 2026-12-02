package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteBadTypeKeepsContent(t *testing.T) {
	d, parent := newTestDriver(t)
	if err := d.Write("a.txt", "keep"); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("a.txt", 123); err == nil {
		t.Fatal("Write(int) err = nil, want error")
	}
	got, _ := os.ReadFile(filepath.Join(parent, "data", "a.txt"))
	if string(got) != "keep" {
		t.Fatalf("content = %q, want %q", got, "keep")
	}
}

func TestRemoveAllRootRejected(t *testing.T) {
	d, parent := newTestDriver(t)
	d.Write("a.txt", "x")
	for _, p := range []string{"", "/", ".", "a/..", "../data"} {
		if err := d.RemoveAll(p); err == nil {
			t.Errorf("RemoveAll(%q) err = nil, want error", p)
		}
	}
	if _, err := os.Stat(filepath.Join(parent, "data", "a.txt")); err != nil {
		t.Fatalf("storage root was emptied: %v", err)
	}
}

func TestFileInfoHelpers(t *testing.T) {
	d, parent := newTestDriver(t)
	root := filepath.Join(parent, "data")
	d.MkdirAll("sub/deep")
	d.Write("sub/a.txt", "a")
	d.Write("sub/deep/b.txt", "b")

	st, err := d.Stat("sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if st.Path() != filepath.Join(root, "sub", "a.txt") {
		t.Errorf("Path() = %q, want full path", st.Path())
	}
	if err := st.Write("new"); err != nil {
		t.Fatalf("Stat().Write: %v", err)
	}
	if err := st.Append("+"); err != nil {
		t.Fatalf("Stat().Append: %v", err)
	}
	if err := st.Touch(); err != nil {
		t.Fatalf("Stat().Touch: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "sub", "a.txt")); string(got) != "new+" {
		t.Fatalf("content = %q, want new+", got)
	}

	list, err := d.List("sub", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range list {
		if f.Name() == "b.txt" {
			if err := f.Remove(); err != nil {
				t.Fatalf("List(recursive) item Remove: %v", err)
			}
		}
	}
	if d.IsFileExists("sub/deep/b.txt") {
		t.Fatal("b.txt still exists")
	}

	list, _ = d.List("sub")
	for _, f := range list {
		if f.Name() == "deep" {
			if err := f.RemoveDir(); err != nil {
				t.Fatalf("List item RemoveDir: %v", err)
			}
		}
	}
	if d.IsDirExists("sub/deep") {
		t.Fatal("sub/deep still exists")
	}

	found, err := d.Search("sub/*.txt")
	if err != nil || len(found) != 1 {
		t.Fatalf("Search = %v, %v", found, err)
	}
	if err := found[0].Remove(); err != nil {
		t.Fatalf("Search item Remove: %v", err)
	}
	if d.IsFileExists("sub/a.txt") {
		t.Fatal("a.txt still exists")
	}
}
