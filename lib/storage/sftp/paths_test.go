package sftp

import "testing"

func TestInitMalformedNoPanic(t *testing.T) {
	for _, s := range []string{"sftp://", "sftp://hostonly", "sftp://user@host", "nonsense"} {
		var d Driver
		if err := d.Init(s); err == nil {
			t.Errorf("Init(%q) err = nil, want error", s)
		}
	}
}

func TestRealPath(t *testing.T) {
	d := &Driver{Dir: "/home/u/data"}
	if got, err := d.getRealPath("a/../b.txt"); err != nil || got != "/home/u/data/b.txt" {
		t.Fatalf("getRealPath = %q, %v", got, err)
	}
	for _, p := range []string{"../x", "a/../../x", "../data2/x", `..\x`} {
		if _, err := d.getRealPath(p); err == nil {
			t.Errorf("getRealPath(%q) err = nil, want error", p)
		}
	}
}

// No server is needed: bad paths must be rejected before any network call.
func TestTraversalRejectedOffline(t *testing.T) {
	d := &Driver{Dir: "/home/u/data"}
	p := "../secret.txt"
	if d.IsFileExists(p) || d.IsDirExists(p) || d.IsDir(p) {
		t.Error("bool check returned true for a path outside the root")
	}
	checks := map[string]error{
		"Write":     d.Write(p, "x"),
		"Append":    d.Append(p, "x"),
		"Touch":     d.Touch(p),
		"Remove":    d.Remove(p),
		"RemoveAll": d.RemoveAll(p),
		"Mkdir":     d.Mkdir(p),
		"MkdirAll":  d.MkdirAll(p),
		"CopyFile":  d.CopyFile("a", p),
		"CopyDir":   d.CopyDir("a", p),
	}
	for name, err := range checks {
		if err == nil {
			t.Errorf("%s(%q) err = nil, want error", name, p)
		}
	}
	if _, err := d.ReadAll(p); err == nil {
		t.Error("ReadAll err = nil")
	}
	if _, err := d.Stat(p); err == nil {
		t.Error("Stat err = nil")
	}
	if _, err := d.List(p); err == nil {
		t.Error("List err = nil")
	}
	if _, err := d.Search("../*.txt"); err == nil {
		t.Error("Search err = nil")
	}
}

func TestRemoveAllRootRejectedOffline(t *testing.T) {
	d := &Driver{Dir: "/home/u/data"}
	for _, p := range []string{"", "/", ".", "a/..", "../data"} {
		if err := d.RemoveAll(p); err == nil {
			t.Errorf("RemoveAll(%q) err = nil, want error", p)
		}
	}
}
