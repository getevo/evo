package ftp

import (
	"fmt"
	"io"
	"os"
	gopath "path"
	"testing"
	"time"
)

// newServerDriver connects to a real FTP server given by EVO_TEST_FTP, e.g.
// ftp://user:pass@127.0.0.1:21/, and works in a fresh sub folder.
// The test is skipped when the variable is not set.
func newServerDriver(t *testing.T) *Driver {
	t.Helper()
	dsn := os.Getenv("EVO_TEST_FTP")
	if dsn == "" {
		t.Skip("EVO_TEST_FTP not set")
	}
	var d Driver
	if err := d.Init(dsn); err != nil {
		t.Fatal(err)
	}
	sub := fmt.Sprintf("t%d", time.Now().UnixNano())
	if err := d.Mkdir(sub); err != nil {
		t.Fatal(err)
	}
	if err := d.SetWorkingDir(sub); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestTouchKeepsContent(t *testing.T) {
	d := newServerDriver(t)
	d.Write("a.txt", "keep")
	if err := d.Touch("a.txt"); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.ReadAllString("a.txt"); got != "keep" {
		t.Fatalf("content = %q, want keep", got)
	}
	if err := d.Touch("new.txt"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("new.txt") {
		t.Fatal("Touch did not create a missing file")
	}
}

func TestMkdirAllExistingParent(t *testing.T) {
	d := newServerDriver(t)
	if err := d.Mkdir("x"); err != nil {
		t.Fatal(err)
	}
	if err := d.MkdirAll("x/y/z"); err != nil {
		t.Fatalf("MkdirAll with existing parent: %v", err)
	}
	if err := d.MkdirAll("x/y/z"); err != nil {
		t.Fatalf("MkdirAll on existing path: %v", err)
	}
	if !d.IsDirExists("x/y/z") {
		t.Fatal("x/y/z not created")
	}
	d.Write("file", "x")
	if err := d.MkdirAll("file/sub"); err == nil {
		t.Fatal("MkdirAll under a file err = nil")
	}
}

func TestCopyDirIsQuiet(t *testing.T) {
	d := newServerDriver(t)
	d.MkdirAll("src/sub")
	d.Write("src/a.txt", "a")
	d.Write("src/sub/b.txt", "b")

	r, w, _ := os.Pipe()
	stdout := os.Stdout
	os.Stdout = w
	err := d.CopyDir("src", "dst")
	os.Stdout = stdout
	w.Close()
	out, _ := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 0 {
		t.Fatalf("CopyDir printed to stdout: %q", out)
	}
	if got, _ := d.ReadAllString("dst/sub/b.txt"); got != "b" {
		t.Fatalf("dst/sub/b.txt = %q", got)
	}
}

func TestServerTraversalRejected(t *testing.T) {
	d := newServerDriver(t)
	if err := d.Write("../escape.txt", "x"); err == nil {
		t.Fatal("Write escaped the working dir")
	}
	if d.IsDirExists("..") {
		t.Fatal("IsDirExists(..) = true")
	}
}

func TestServerRemoveAllRoot(t *testing.T) {
	d := newServerDriver(t)
	d.Write("a.txt", "x")
	for _, p := range []string{"", "/", "../" + gopath.Base(d.WorkingDir())} {
		if err := d.RemoveAll(p); err == nil {
			t.Fatalf("RemoveAll(%q) err = nil", p)
		}
	}
	if !d.IsFileExists("a.txt") {
		t.Fatal("root was emptied")
	}
}

func TestServerFileInfoHelpers(t *testing.T) {
	d := newServerDriver(t)
	d.MkdirAll("sub/deep")
	d.Write("sub/a.txt", "a")
	d.Write("sub/deep/b.txt", "b")

	st, err := d.Stat("sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if st.Path() != gopath.Join(d.WorkingDir(), "sub/a.txt") {
		t.Errorf("Path() = %q", st.Path())
	}
	if err := st.Write("new"); err != nil {
		t.Fatal(err)
	}
	if err := st.Append("+"); err != nil {
		t.Fatal(err)
	}
	if err := st.Touch(); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.ReadAllString("sub/a.txt"); got != "new+" {
		t.Fatalf("content = %q, want new+", got)
	}
	list, _ := d.List("sub", true)
	for _, f := range list {
		if f.Name() == "b.txt" {
			if err := f.Remove(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if d.IsFileExists("sub/deep/b.txt") {
		t.Fatal("b.txt still exists")
	}
	list, _ = d.List("")
	for _, f := range list {
		if f.Name() == "sub" {
			if err := f.RemoveDir(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if d.IsDirExists("sub") {
		t.Fatal("sub still exists")
	}
}
