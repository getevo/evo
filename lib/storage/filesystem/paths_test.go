package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestDriver(t *testing.T) (*Driver, string) {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "data")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	// sibling dir that shares the prefix of the storage dir
	if err := os.Mkdir(filepath.Join(parent, "data2"), 0755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(parent, "secret.txt"), []byte("secret"), 0644)
	os.WriteFile(filepath.Join(parent, "data2", "secret.txt"), []byte("secret"), 0644)
	var d = &Driver{}
	if err := d.Init("fs://" + filepath.ToSlash(dir)); err != nil {
		t.Fatal(err)
	}
	return d, parent
}

func TestIsFileExistsUsesWorkingDir(t *testing.T) {
	d, _ := newTestDriver(t)
	if err := d.Write("a.txt", "x"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("a.txt") {
		t.Fatal("IsFileExists(a.txt) = false, want true")
	}
	if d.IsFileExists("missing.txt") {
		t.Fatal("IsFileExists(missing.txt) = true, want false")
	}
}

func TestPathTraversalRejected(t *testing.T) {
	d, parent := newTestDriver(t)
	bad := []string{"../secret.txt", "a/../../secret.txt", "../data2/secret.txt", `..\secret.txt`}
	for _, p := range bad {
		if filepath.Separator != '\\' && p == `..\secret.txt` {
			continue // backslash is a normal file name char on unix
		}
		if _, err := d.ReadAll(p); err == nil {
			t.Errorf("ReadAll(%q) err = nil, want error", p)
		}
		if err := d.Write(p, "pwned"); err == nil {
			t.Errorf("Write(%q) err = nil, want error", p)
		}
		if err := d.Append(p, "pwned"); err == nil {
			t.Errorf("Append(%q) err = nil, want error", p)
		}
		if err := d.Touch(p); err == nil {
			t.Errorf("Touch(%q) err = nil, want error", p)
		}
		if _, err := d.Stat(p); err == nil {
			t.Errorf("Stat(%q) err = nil, want error", p)
		}
		if _, err := d.GetMetadata(p); err == nil {
			t.Errorf("GetMetadata(%q) err = nil, want error", p)
		}
		if err := d.SetMetadata(p, nil); err == nil {
			t.Errorf("SetMetadata(%q) err = nil, want error", p)
		}
		if err := d.Remove(p); err == nil {
			t.Errorf("Remove(%q) err = nil, want error", p)
		}
		if err := d.CopyFile(p, "copy.txt"); err == nil {
			t.Errorf("CopyFile(%q, copy.txt) err = nil, want error", p)
		}
		if err := d.CopyFile("copy-src.txt", p); err == nil {
			t.Errorf("CopyFile(copy-src.txt, %q) err = nil, want error", p)
		}
		if d.IsFileExists(p) {
			t.Errorf("IsFileExists(%q) = true, want false", p)
		}
	}
	for _, p := range []string{"..", "../data2", "a/../.."} {
		if d.IsDirExists(p) || d.IsDir(p) {
			t.Errorf("IsDirExists/IsDir(%q) = true, want false", p)
		}
		if _, err := d.List(p); err == nil {
			t.Errorf("List(%q) err = nil, want error", p)
		}
		if err := d.Mkdir(p + "/x"); err == nil {
			t.Errorf("Mkdir(%q) err = nil, want error", p+"/x")
		}
		if err := d.MkdirAll(p + "/y/z"); err == nil {
			t.Errorf("MkdirAll(%q) err = nil, want error", p+"/y/z")
		}
		if err := d.CopyDir(p, "copied"); err == nil {
			t.Errorf("CopyDir(%q, copied) err = nil, want error", p)
		}
		if err := d.RemoveAll(p + "/data2"); err == nil {
			t.Errorf("RemoveAll(%q) err = nil, want error", p+"/data2")
		}
	}
	if res, err := d.Search("../*.txt"); err == nil && len(res) > 0 {
		t.Errorf("Search(../*.txt) returned %d files outside the storage dir", len(res))
	}
	if _, err := os.Stat(filepath.Join(parent, "data2", "secret.txt")); err != nil {
		t.Fatalf("sibling file was removed: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(parent, "secret.txt")); string(b) != "secret" {
		t.Fatalf("file outside storage dir was modified: %q", b)
	}
}

func TestPathsInsideWorkingDir(t *testing.T) {
	d, _ := newTestDriver(t)
	if err := d.MkdirAll("a/b"); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("a/b/../f.txt", "hello"); err != nil {
		t.Fatal(err)
	}
	if s, err := d.ReadAllString("a/f.txt"); err != nil || s != "hello" {
		t.Fatalf("ReadAllString = %q, %v", s, err)
	}
	if err := d.CopyFile("a/f.txt", "/g.txt"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("g.txt") {
		t.Fatal("CopyFile did not write into the working dir")
	}
	if err := d.CopyDir("a", "c"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("c/f.txt") {
		t.Fatal("CopyDir did not copy into the working dir")
	}
	res, err := d.Search("/a/*.txt")
	if err != nil || len(res) != 1 {
		t.Fatalf("Search = %v, %v; want 1 result", res, err)
	}
	if !d.IsDir("") || !d.IsDirExists(".") {
		t.Fatal("root dir should exist")
	}
}

func TestSetWorkingDir(t *testing.T) {
	d, parent := newTestDriver(t)
	// absolute dir must replace the working dir, not be joined onto it
	if err := d.SetWorkingDir(filepath.Join(parent, "data2")); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("secret.txt") {
		t.Fatalf("SetWorkingDir(abs) Dir = %s", d.Dir)
	}
	// relative dir resolves against the current working dir
	if err := d.SetWorkingDir("../data"); err != nil {
		t.Fatal(err)
	}
	if d.Dir != filepath.Join(parent, "data") {
		t.Fatalf("SetWorkingDir(rel) Dir = %s", d.Dir)
	}
	// relative Init resolves against the process CWD
	var d2 = &Driver{}
	if err := d2.Init("fs://./"); err != nil {
		t.Fatal(err)
	}
	if wd, _ := os.Getwd(); d2.Dir != wd {
		t.Fatalf("Init(fs://./) Dir = %s, want %s", d2.Dir, wd)
	}
}

func TestSetWorkingDirInvalidKeepsOldDir(t *testing.T) {
	d, parent := newTestDriver(t)
	want := d.Dir
	if err := d.SetWorkingDir(filepath.Join(parent, "missing")); err == nil {
		t.Fatal("SetWorkingDir(missing) err = nil, want error")
	}
	if d.Dir != want {
		t.Fatalf("Dir = %s after failed SetWorkingDir, want %s", d.Dir, want)
	}
}
