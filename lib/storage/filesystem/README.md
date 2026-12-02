# filesystem driver

Stores files in a folder on the local disk. Every path you pass is inside that folder. For the shared API, see [../README.md](../README.md).

```go
if _, err := storage.NewStorageInstance("local", "fs:///var/data"); err != nil {
	log.Fatal(err)
}
s := storage.GetStorage("local")

s.MkdirAll("logs")
s.Write("logs/app.log", "started\n")
s.Append("logs/app.log", "ready\n")
```

## Connection string

```
fs://<folder>
```

| Example | Root |
|---|---|
| `fs:///var/data` | `/var/data` |
| `fs://./data` | `data` inside the process's current folder |
| `fs://C:/data` | `C:\data` on Windows |

The folder must already exist, or you get `invalid dir ...`. The path can't contain `?`.

## Paths stay inside the folder

Every path is joined onto the storage folder. A leading `/` means the storage folder too.

```go
s.Write("a.txt", "x")       // /var/data/a.txt
s.Write("/a.txt", "x")      // /var/data/a.txt
s.Write("a/../b.txt", "x")  // /var/data/b.txt, fine
s.Write("../x.txt", "x")    // error: path "../x.txt" escapes the storage root
```

Every method checks this, including `IsFileExists`, `Search` and `CopyFile`. A path that escapes makes the `Is...` methods return `false`, and the others return an error.

One honest limit: the check looks at the path text only. If there's a symlink inside the folder that points somewhere else, reads and writes through it go outside the folder. Don't create symlinks in a storage folder that handles user input.

## Changing the folder

```go
err := s.SetWorkingDir("/var/other") // absolute: used as is
err = s.SetWorkingDir("../archive")  // relative: from the current folder
```

The new folder must exist. If it doesn't, you get an error and the old folder stays. `SetWorkingDir` is not limited to the current folder, so `..` works here on purpose.

## Things to know

- `Write` does not create missing folders. Call `MkdirAll` first, or you get a "cannot find the path" error.
- `Write` and `Append` take `string` or `[]byte` only. A wrong type returns an error and leaves the file as it was.
- `Mkdir` fails if the folder already exists. `MkdirAll` doesn't.
- `Mkdir` and `MkdirAll` use `0755` unless you pass a mode: `s.Mkdir("tmp", 0700)`.
- `Remove` deletes one file or one empty folder. Use `RemoveAll` for a folder with files in it.
- `Touch` creates an empty file, or sets the time on an existing one. It keeps the content.
- `Search` uses `filepath.Glob`. `*` matches inside one folder only, and `**` is not supported.
- `SetMetadata` does nothing. `GetMetadata` returns `name`, `size`, `is_dir`, `mode`, and `mod_time` as Unix seconds.
- `FileInfo.Path()` from `Stat`, `List` and `Search` is the absolute path on disk. Don't pass it back into the storage. Use `Name()` and build the relative path yourself. The `FileInfo` helpers (`Write`, `Append`, `Remove`, `RemoveDir`, `Touch`) work fine, they use the path inside the root.

## Warning: RemoveAll on the root

```go
s.RemoveAll("") // error: refusing to remove the storage root
```

`RemoveAll` with `""`, `"/"`, `"."` or anything that cleans to the root returns an error. Older versions deleted the root folder itself here.
