# storage

One API for files, wherever they live. You can keep files on the local disk, in an S3 bucket, or on an SFTP or FTP server. Your code calls the same methods in every case.

You create a storage once with a name and a connection string. Then you get it by name anywhere in your app.

```go
package main

import (
	"fmt"
	"log"

	"github.com/getevo/evo/v2/lib/storage"
)

func main() {
	// The folder must already exist.
	if _, err := storage.NewStorageInstance("local", "fs:///var/data"); err != nil {
		log.Fatal(err)
	}

	s := storage.GetStorage("local")
	if err := s.Write("hello.txt", "Hello world"); err != nil {
		log.Fatal(err)
	}

	text, err := s.ReadAllString("hello.txt")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(text) // Hello world
}
```

## Drivers and connection strings

The part before `://` picks the driver.

| Driver | Connection string | Details |
|---|---|---|
| Local disk | `fs:///var/data` | [filesystem/README.md](filesystem/README.md) |
| S3 and S3-compatible | `s3://KEY:SECRET@host/bucket/prefix?region=eu-west-1` | [s3/README.md](s3/README.md) |
| SFTP | `sftp://user:pass@host:22/folder` | [sftp/README.md](sftp/README.md) |
| FTP | `ftp://user:pass@host:21/folder` | [ftp/README.md](ftp/README.md) |

Nothing in the string is URL-decoded. So `%40` stays `%40`, it doesn't turn into `@`. Each driver page lists which characters you can't use in a password.

## Create and get a storage

```go
// Create it once, at startup.
_, err := storage.NewStorageInstance("uploads", "s3://KEY:SECRET@s3.eu-west-1.amazonaws.com/my-bucket/uploads?region=eu-west-1")
if err != nil {
	log.Fatal(err)
}

// Get it anywhere later.
s := storage.GetStorage("uploads")
if s == nil {
	log.Fatal("storage uploads not found")
}
```

`NewStorageInstance` returns an error if the name is already taken, if the string has no `proto://`, or if the driver can't start.

You can ask for all storages too. `Instances()` gives you a copy of the map, so changing it doesn't touch the real list.

```go
for name, s := range storage.Instances() {
	fmt.Println(name, s.Type()) // e.g. "uploads s3"
}
```

The pool is safe to use from many goroutines. Use these functions, not the exported `storage.Pool` map, because the map itself has no lock. There's no way to remove a storage once you add it.

### Passing a storage to your own functions

The `storage` package doesn't re-export the driver type. Import `lib` for it:

```go
import "github.com/getevo/evo/v2/lib/storage/lib"

func saveReport(s lib.Driver, body []byte) error {
	return s.Write("reports/today.csv", body)
}
```

## Paths

Every path you pass is relative to the storage root (the folder or prefix in the connection string). A leading `/` also means "the storage root", not the root of the disk.

```go
s.Write("a.txt", "x")  // <root>/a.txt
s.Write("/a.txt", "x") // same file
```

The filesystem and S3 drivers reject any path that climbs out of the root with `..`. You get an error like `path "../x" escapes the storage root`. SFTP and FTP do not check this yet, so don't pass user input to them as a path without cleaning it first.

## Writing

Content must be a `string` or a `[]byte`. Anything else returns `invalid content type`.

```go
err := s.Write("notes.txt", "first line\n")       // create or overwrite
err = s.Append("notes.txt", []byte("second line\n")) // add to the end, creates the file if missing
err = s.WriteJson("user.json", map[string]any{"id": 7, "name": "Sara"})
```

Be careful on the local disk: `Write("x.txt", 5)` empties `x.txt` first and then returns the error.

`Touch` creates an empty file, or updates the time on a file that's already there. On FTP it empties the file. See the driver table below.

```go
err := s.Touch("ready.flag")
```

## Reading

```go
data, err := s.ReadAll("photo.jpg")         // []byte
text, err := s.ReadAllString("notes.txt")   // string
```

## Does it exist?

```go
if s.IsFileExists("notes.txt") { /* ... */ }
if s.IsDirExists("images") { /* ... */ }
if s.IsDir("images") { /* same as IsDirExists */ }
```

All three return `false` on any error, including a bad path.

## Info about a file

```go
info, err := s.Stat("notes.txt")
if err != nil {
	log.Fatal(err)
}
fmt.Println(info.Name(), info.Size(), info.ModTime())
```

`Stat` returns a `FileInfo` with `Name()`, `Path()`, `Dir()`, `Extension()`, `Size()`, `Mode()`, `ModTime()`, `IsDir()` and `Sys()`.

`Path()` is the full path on the backend, not the path you passed in. On the local disk it's the absolute path. On S3 it's the full key, prefix included. Don't feed `Path()` back into `s.ReadAll` or `s.Remove`. Build the relative path yourself from `Name()`:

```go
files, _ := s.List("images")
for _, f := range files {
	if !f.IsDir() {
		s.Remove("images/" + f.Name())
	}
}
```

`FileInfo` also has `Write`, `Append`, `Remove`, `RemoveDir` and `Touch`. They pass `Path()` back to the storage. So right now they only work when the root is the very top, like S3 with no prefix. On the local disk they fail. Use the storage methods instead.

## Folders

```go
err := s.Mkdir("images")          // one level
err = s.MkdirAll("images/2026/12") // all missing levels
```

On the local disk, `Write` does not create missing folders. Call `MkdirAll` first. S3 doesn't need folders at all.

## Listing

```go
files, err := s.List("images")        // only this folder
all, err := s.List("images", true)    // this folder and everything under it
root, err := s.List("")               // the storage root
```

## Searching

```go
txt, err := s.Search("logs/*.txt")
```

On the local disk `*` matches inside one folder only, like a shell. On S3, SFTP and FTP, `*` also matches `/`, so `logs/*.txt` finds `logs/2026/a.txt` too.

## Copy

```go
err := s.CopyFile("a.txt", "backup/a.txt")
err = s.CopyDir("images", "images-backup")
```

Both copy inside the same storage. To copy between two storages, read from one and write to the other:

```go
data, err := local.ReadAll("a.txt")
if err == nil {
	err = remote.Write("a.txt", data)
}
```

## Delete

```go
err := s.Remove("a.txt")       // one file
err = s.RemoveAll("old-logs")  // a folder and everything inside it
```

**Warning:** `RemoveAll("")` (or `"/"` or `"."`) deletes the whole storage. On the local disk, SFTP and FTP it deletes the root folder itself too, so every later call fails until you create the folder again. On S3 with no prefix it deletes every object in the bucket. Never pass an empty or unchecked path to `RemoveAll`.

## Metadata

```go
meta, err := s.GetMetadata("photo.jpg")
fmt.Println((*meta)["size"], (*meta)["mod_time"])

err = s.SetMetadata("photo.jpg", lib.Metadata{"owner": "sara"})
```

`GetMetadata` always gives you `name`, `size`, `is_dir`, `mode` and `mod_time`. Only S3 stores your own keys. On the other drivers `SetMetadata` does nothing and returns `nil`.

## Working dir

```go
fmt.Println(s.WorkingDir())  // the current root
err := s.SetWorkingDir("/var/other")
```

Each driver handles this a bit differently. See the driver pages.

## Driver differences

| | fs | s3 | sftp | ftp |
|---|---|---|---|---|
| Blocks `..` escape | yes | yes | no | no |
| `Write` makes parent folders | no | not needed | no | no |
| `Touch` on an existing file | updates time | keeps content, updates time | updates time | empties the file |
| `*` in `Search` crosses `/` | no | yes | yes | yes |
| Own metadata keys | no | yes | no | no |
| `Mkdir` permissions used | yes | no | no | no |

Driver pages:

- [filesystem/README.md](filesystem/README.md)
- [s3/README.md](s3/README.md)
- [sftp/README.md](sftp/README.md)
- [ftp/README.md](ftp/README.md)
