package s3

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/getevo/evo/v2/lib/storage/lib"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

var config = "s3://username:password@host.tld/bucket/dir/?region=us-west-1"

func TestDriver_Write(t *testing.T) {
	var s3 = Driver{}
	fmt.Println(s3.Init(config))

	//fmt.Println(s3.Write("./././myfile.txt", "hello world"))

	//fmt.Println(s3.Write("mydir/myfile.txt", "hello world 2"))

	/*	fmt.Println("is dir mydir?", s3.IsDirExists("mydir"))
		fmt.Println("is dir mydir2?", s3.IsDirExists("mydir2"))

		var ts = time.Now().Format("2006-01-02-15-04-03")
		fmt.Println("create dir?"+"mydir/"+ts, s3.Mkdir("mydir/"+ts))
		fmt.Println("exists dir?"+"mydir/"+ts, s3.IsDirExists("mydir/"+ts))

		fmt.Println("exists mydir/myfile.txt?", s3.IsFileExists("mydir/myfile.txt"))

		fmt.Println("IS DIR EXISTS?"+"mydir/myfile.txt"+ts, s3.IsDirExists("mydir/myfile.txt"))

		fmt.Println("path is dir?"+"mydir/myfile.txt"+ts, s3.IsDir("mydir/myfile.txt"))
		fmt.Println("path is dir?"+"mydir/"+ts, s3.IsDir("mydir/"))

		var s, _ = s3.Stat("mydir/myfile.txt")
		fmt.Println(s.Name(), s.Size(), s.ModTime())
		fmt.Println(s3.SetMetadata("mydir/myfile.txt", map[string]string{
			"hello": "world",
		}))

		fmt.Println(s3.CopyFile("./mydir/myfile.txt", "mydir/myfile.copy.txt"))
		fmt.Println(s3.GetMetadata("mydir/myfile.txt"))*/
	/*	fmt.Println("create mydir/file_to_delete.txt", s3.Touch("mydir/file_to_delete.txt"))
		fmt.Println(s3.CopyDir("./mydir", "./copy"))

		fmt.Println(s3.Remove("mydir/file_to_delete.txt"))
		fmt.Println(s3.RemoveAll("copy"))*/

	var files, err = s3.List("./", true)
	fmt.Println(err)
	for _, file := range files {
		fmt.Println(file.Path(), "is dir?", file.IsDir())
	}
}

// newTestDriver returns a driver backed by an in-process fake S3 server.
func newTestDriver(t *testing.T) *Driver {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("bkt"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)

	var d Driver
	if err := d.Init("s3://key:secret@" + strings.TrimPrefix(srv.URL, "https://") + "/bkt/root"); err != nil {
		t.Fatal(err)
	}
	opts := d.session.Options()
	opts.HTTPClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	d.session = awss3.New(opts)
	return &d
}

func TestAppend(t *testing.T) {
	d := newTestDriver(t)

	if err := d.Write("a.txt", "hello"); err != nil {
		t.Fatal(err)
	}
	if err := d.Append("a.txt", " world"); err != nil {
		t.Fatalf("append to existing file: %v", err)
	}
	if got, _ := d.ReadAllString("a.txt"); got != "hello world" {
		t.Fatalf("got %q, want %q", got, "hello world")
	}

	// Like the filesystem driver, Append creates a missing file.
	if err := d.Append("new.txt", []byte("first")); err != nil {
		t.Fatalf("append to missing file: %v", err)
	}
	if got, _ := d.ReadAllString("new.txt"); got != "first" {
		t.Fatalf("got %q, want %q", got, "first")
	}
}

func TestGetMetadataWithoutUserMetadata(t *testing.T) {
	d := newTestDriver(t)

	if err := d.Write("plain.txt", "1234567"); err != nil {
		t.Fatal(err)
	}
	meta, err := d.GetMetadata("plain.txt")
	if err != nil {
		t.Fatal(err)
	}
	if (*meta)["size"] != "7" || (*meta)["name"] != "plain.txt" {
		t.Fatalf("unexpected metadata: %v", *meta)
	}
}

func putRaw(t *testing.T, d *Driver, key, body string) {
	t.Helper()
	_, err := d.session.PutObject(context.Background(), &awss3.PutObjectInput{
		Bucket: aws.String("bkt"), Key: aws.String(key), Body: strings.NewReader(body),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func listPaths(t *testing.T, d *Driver, p string, recursive bool) map[string]bool {
	t.Helper()
	files, err := d.List(p, recursive)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]bool{}
	for _, f := range files {
		k := f.Path()
		if f.IsDir() {
			k += "/"
		}
		if m[k] {
			t.Fatalf("duplicate entry %q", k)
		}
		m[k] = true
	}
	return m
}

func TestDirPrefixDoesNotMatchSiblings(t *testing.T) {
	d := newTestDriver(t)
	for _, k := range []string{"data/a.txt", "data/sub/b.txt", "data2/c.txt", "datafile"} {
		if err := d.Write(k, "x"); err != nil {
			t.Fatal(err)
		}
	}

	got := listPaths(t, d, "data", true)
	for k := range got {
		if strings.HasPrefix(k, "root/data2") || strings.HasPrefix(k, "root/datafile") {
			t.Fatalf("List(data) returned sibling %q", k)
		}
	}

	if !d.IsDirExists("data") || d.IsDirExists("dat") {
		t.Fatal("IsDirExists matched a partial name")
	}

	if err := d.CopyDir("data", "copy"); err != nil {
		t.Fatal(err)
	}
	if d.IsFileExists("copy2/c.txt") || d.IsFileExists("copyfile") {
		t.Fatal("CopyDir copied a sibling")
	}
	if !d.IsFileExists("copy/sub/b.txt") {
		t.Fatal("CopyDir missed copy/sub/b.txt")
	}

	if err := d.RemoveAll("data"); err != nil {
		t.Fatal(err)
	}
	if d.IsFileExists("data/a.txt") || d.IsFileExists("data/sub/b.txt") {
		t.Fatal("RemoveAll left files behind")
	}
	if !d.IsFileExists("data2/c.txt") || !d.IsFileExists("datafile") {
		t.Fatal("RemoveAll(data) deleted a sibling")
	}

	// RemoveAll on a plain file still removes it.
	if err := d.RemoveAll("datafile"); err != nil {
		t.Fatal(err)
	}
	if d.IsFileExists("datafile") {
		t.Fatal("RemoveAll(file) did not remove the file")
	}
}

func TestListPaginates(t *testing.T) {
	d := newTestDriver(t)

	// Make sure the fake server really pages, or this test proves nothing.
	const n = 1005
	for i := 0; i < n; i++ {
		putRaw(t, d, fmt.Sprintf("root/many/f%04d", i), "")
	}
	page, err := d.session.ListObjectsV2(context.Background(), &awss3.ListObjectsV2Input{
		Bucket: aws.String("bkt"), Prefix: aws.String("root/many/"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !aws.ToBool(page.IsTruncated) || len(page.Contents) >= n {
		t.Fatalf("fake server did not page: truncated=%v len=%d", aws.ToBool(page.IsTruncated), len(page.Contents))
	}

	if got := len(listPaths(t, d, "many", false)); got != n {
		t.Fatalf("List: got %d entries, want %d", got, n)
	}
	found, err := d.Search("many/f*")
	if err != nil {
		t.Fatal(err)
	}
	files := 0
	for _, f := range found {
		if !f.IsDir() {
			files++
		}
	}
	if files != n {
		t.Fatalf("Search: got %d files, want %d", files, n)
	}
	if err := d.CopyDir("many", "many2"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists(fmt.Sprintf("many2/f%04d", n-1)) {
		t.Fatal("CopyDir stopped after the first page")
	}
	if err := d.RemoveAll("many"); err != nil {
		t.Fatal(err)
	}
	if d.IsDirExists("many") {
		t.Fatal("RemoveAll stopped after the first page")
	}
}

func TestListNonRecursive(t *testing.T) {
	d := newTestDriver(t)
	for _, k := range []string{"sub/a.txt", "sub/inner/b.txt", "sub/inner/c.txt"} {
		if err := d.Write(k, "x"); err != nil {
			t.Fatal(err)
		}
	}
	// A key with a backslash: S3 keys only use "/" as separator, so this
	// is a file named `a\b.txt`. filepath on Windows (and the old code on
	// any OS) treated it differently.
	putRaw(t, d, `root/sub/a\b.txt`, "x")
	if err := d.Mkdir("sub/empty"); err != nil {
		t.Fatal(err)
	}

	got := listPaths(t, d, "sub", false)
	want := map[string]bool{
		"root/sub/a.txt":   true,
		`root/sub/a\b.txt`: true,
		"root/sub/inner/":  true,
		"root/sub/empty/":  true,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestListRecursive(t *testing.T) {
	d := newTestDriver(t)
	if err := d.Write("sub/inner/b.txt", "x"); err != nil {
		t.Fatal(err)
	}
	got := listPaths(t, d, "sub", true)
	want := map[string]bool{
		"root/sub/inner/":      true,
		"root/sub/inner/b.txt": true,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTouchKeepsContent(t *testing.T) {
	d := newTestDriver(t)
	if err := d.Write("t.txt", "keep me"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMetadata("t.txt", lib.Metadata{"owner": "bob"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Touch("t.txt"); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.ReadAllString("t.txt"); got != "keep me" {
		t.Fatalf("Touch changed content to %q", got)
	}
	meta, err := d.GetMetadata("t.txt")
	if err != nil {
		t.Fatal(err)
	}
	if (*meta)["Owner"] != "bob" && (*meta)["owner"] != "bob" {
		t.Fatalf("Touch lost metadata: %v", *meta)
	}

	if err := d.Touch("new.txt"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("new.txt") {
		t.Fatal("Touch did not create a missing file")
	}
}

func TestPathTraversalRejected(t *testing.T) {
	d := newTestDriver(t)
	putRaw(t, d, "secret.txt", "top secret")

	if _, err := d.ReadAll("../secret.txt"); err == nil {
		t.Fatal("ReadAll escaped the root dir")
	}
	if _, err := d.ReadAll(`..\secret.txt`); err == nil {
		t.Fatal(`ReadAll escaped the root dir via backslash`)
	}
	if err := d.Write("a/../../x.txt", "x"); err == nil {
		t.Fatal("Write escaped the root dir")
	}
	if err := d.RemoveAll(".."); err == nil {
		t.Fatal("RemoveAll escaped the root dir")
	}
	if d.IsFileExists("../secret.txt") {
		t.Fatal("IsFileExists escaped the root dir")
	}
	// ".." that stays inside the root is fine.
	if err := d.Write("a/../ok.txt", "x"); err != nil {
		t.Fatal(err)
	}
	if !d.IsFileExists("ok.txt") {
		t.Fatal("a/../ok.txt was not stored as ok.txt")
	}
	// A root dir that is only a prefix of the key must not count.
	d.Dir = "root"
	if _, err := d.ReadAll("../rootx/secret.txt"); err == nil {
		t.Fatal("ReadAll escaped into a sibling with the same prefix")
	}
}

func TestRealPathEmptyRoot(t *testing.T) {
	d := &Driver{}
	cases := map[string]string{"": "", ".": "", "/a/b": "a/b", "a//b/": "a/b", `a\b`: "a/b"}
	for in, want := range cases {
		got, err := d.getRealPath(in)
		if err != nil || got != want {
			t.Fatalf("getRealPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := d.getRealPath("../x"); err == nil {
		t.Fatal("../x accepted with empty root")
	}
}
