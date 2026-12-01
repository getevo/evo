package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDriver_Init(t *testing.T) {
	var fs = Driver{}
	dir := t.TempDir()
	fs.Init("fs://" + filepath.ToSlash(dir))
	fs.Write("testfile", "test")
	fs.Append("testfile", "\r\nline2")
	if got, err := os.ReadFile(filepath.Join(dir, "testfile")); err != nil || string(got) != "test\r\nline2" {
		t.Fatalf("Write/Append did not use the working dir: %q, %v", got, err)
	}
	var m, err = fs.GetMetadata("Konica_Minolta_DiMAGE_Z3.jpg")
	fmt.Println(m, err)
}
