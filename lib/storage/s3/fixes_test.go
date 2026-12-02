package s3

import "testing"

func TestRemoveAllRootRejected(t *testing.T) {
	d := newTestDriver(t)
	d.Write("a.txt", "x")
	for _, p := range []string{"", "/", ".", "a/..", "../root"} {
		if err := d.RemoveAll(p); err == nil {
			t.Errorf("RemoveAll(%q) err = nil, want error", p)
		}
	}
	if !d.IsFileExists("a.txt") {
		t.Fatal("bucket root was emptied")
	}
}

func TestFileInfoHelpers(t *testing.T) {
	d := newTestDriver(t)
	d.Write("sub/a.txt", "a")
	d.Write("sub/deep/b.txt", "b")
	d.Write("sub/c.log", "c")

	st, err := d.Stat("sub/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if st.Path() != "root/sub/a.txt" {
		t.Errorf("Path() = %q, want the full key", st.Path())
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

	found, err := d.Search("sub/*.log")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if f.Name() == "c.log" {
			if err := f.Remove(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if d.IsFileExists("sub/c.log") {
		t.Fatal("c.log still exists")
	}

	list, _ = d.List("")
	for _, f := range list {
		if f.Name() == "sub" {
			if err := f.RemoveDir(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if d.IsFileExists("sub/a.txt") {
		t.Fatal("sub was not removed")
	}
}
