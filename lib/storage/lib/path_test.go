package lib

import (
	"io/fs"
	"testing"
	"time"
)

func TestResolvePath(t *testing.T) {
	ok := []struct{ root, p, want string }{
		{"/home/u/data", "a.txt", "/home/u/data/a.txt"},
		{"/home/u/data", "a/../b.txt", "/home/u/data/b.txt"},
		{"/home/u/data", "", "/home/u/data"},
		{"/home/u/data", "/x", "/home/u/data/x"},
		{"/home/u/data", `a\b`, "/home/u/data/a/b"},
		{"data", "a", "data/a"},
		{"", "a", "a"},
		{"", "", "."},
		{"/", "../a", "/a"},
	}
	for _, c := range ok {
		got, err := ResolvePath(c.root, c.p)
		if err != nil || got != c.want {
			t.Errorf("ResolvePath(%q, %q) = %q, %v; want %q", c.root, c.p, got, err, c.want)
		}
	}
	bad := []struct{ root, p string }{
		{"/home/u/data", "../x"},
		{"/home/u/data", "a/../../x"},
		{"/home/u/data", "../data2/x"},
		{"/home/u/data", `..\x`},
		{"data", "../x"},
		{"", "../x"},
		{"", ".."},
	}
	for _, c := range bad {
		if got, err := ResolvePath(c.root, c.p); err == nil {
			t.Errorf("ResolvePath(%q, %q) = %q, want error", c.root, c.p, got)
		}
	}
}

// recDriver records the path each call receives.
type recDriver struct {
	Driver
	got []string
}

func (r *recDriver) Write(p string, _ any) error  { r.got = append(r.got, p); return nil }
func (r *recDriver) Append(p string, _ any) error { r.got = append(r.got, p); return nil }
func (r *recDriver) Remove(p string) error        { r.got = append(r.got, p); return nil }
func (r *recDriver) RemoveAll(p string) error     { r.got = append(r.got, p); return nil }
func (r *recDriver) Touch(p string) error         { r.got = append(r.got, p); return nil }

func TestFileInfoHelpersUseRelPath(t *testing.T) {
	d := &recDriver{}
	f := NewFileInfo("/srv/root/a/b.txt", 1, 0644, time.Now(), false, nil, d).WithRelPath("a/b.txt")
	f.Write("x")
	f.Append("x")
	f.Touch()
	f.Remove()
	dir := NewFileInfo("/srv/root/a", 0, fs.ModeDir, time.Now(), true, nil, d).WithRelPath("a")
	dir.RemoveDir()
	want := []string{"a/b.txt", "a/b.txt", "a/b.txt", "a/b.txt", "a"}
	if len(d.got) != len(want) {
		t.Fatalf("got %v, want %v", d.got, want)
	}
	for i := range want {
		if d.got[i] != want[i] {
			t.Errorf("call %d got %q, want %q", i, d.got[i], want[i])
		}
	}
	if f.Path() != "/srv/root/a/b.txt" {
		t.Errorf("Path() = %q, must stay the full backend path", f.Path())
	}
	// FileInfo built without a rel path keeps the old behavior.
	d.got = nil
	NewFileInfo("x.txt", 1, 0644, time.Now(), false, nil, d).Write("x")
	if len(d.got) != 1 || d.got[0] != "x.txt" {
		t.Errorf("fallback got %v, want [x.txt]", d.got)
	}
}
