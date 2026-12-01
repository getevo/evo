package s3

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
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
