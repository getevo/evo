package sftp

import (
	"fmt"
	"os"
	gopath "path"
	"testing"
	"time"
)

// newServerDriver connects to a real SFTP server given by EVO_TEST_SFTP, e.g.
// sftp://user:pass@127.0.0.1:2222/upload, and works in a fresh sub folder.
// The test is skipped when the variable is not set.
func newServerDriver(t *testing.T) *Driver {
	t.Helper()
	dsn := os.Getenv("EVO_TEST_SFTP")
	if dsn == "" {
		t.Skip("EVO_TEST_SFTP not set")
	}
	var d Driver
	if err := d.Init(dsn); err != nil {
		t.Fatal(err)
	}
	sub := fmt.Sprintf("t%d", time.Now().UnixNano())
	if err := d.Mkdir(sub); err != nil {
		t.Fatal(err)
	}
	d.SetWorkingDir(gopath.Join(d.WorkingDir(), sub))
	return &d
}

func TestTouchUsesWorkingDir(t *testing.T) {
	d := newServerDriver(t)
	if err := d.Touch("new.txt"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("new.txt") {
		t.Fatal("Touch did not create the file inside the working dir")
	}
	d.Write("a.txt", "keep")
	if err := d.Touch("a.txt"); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.ReadAllString("a.txt"); got != "keep" {
		t.Fatalf("content = %q, want keep", got)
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
