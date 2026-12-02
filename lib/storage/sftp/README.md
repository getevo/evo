# sftp driver

Stores files on a server over SFTP (file transfer over SSH). It logs in with a user name and password. For the shared API, see [../README.md](../README.md).

```go
_, err := storage.NewStorageInstance("backup", "sftp://deploy:s3cret@files.example.com:22//srv/backup")
if err != nil {
	log.Fatal(err)
}
s := storage.GetStorage("backup")

s.MkdirAll("2026/12")
s.Write("2026/12/db.sql", dump) // /srv/backup/2026/12/db.sql
```

## Connection string

```
sftp://<user>:<password>@<host>[:<port>][/<folder>]
```

| Example | Root folder |
|---|---|
| `sftp://u:p@host` | the folder the server starts you in (usually home) |
| `sftp://u:p@host/data` | `data` inside that start folder |
| `sftp://u:p@host//srv/data` | `/srv/data` (note the two slashes) |

Some rules:

- The port is `22` if you leave it out.
- The first `/` after the host is a separator. To start from the disk root, add a second one: `//srv/data`.
- The folder can use only letters, digits, `-`, `_`, `.` and `/`. If it has a space or any other character, the folder is cut off there without an error.
- The password can't contain `:` or `?`. Nothing is URL-decoded.
- A string the driver can't read returns an error.
- It connects right away, with a 3 second timeout. If the server is down, `NewStorageInstance` returns the error.

## Things to know

- **`..` is checked.** A path that climbs out of the root folder returns `path "../x" escapes the storage root`. The `Is...` methods return `false`.
- **Host key is not checked.** The driver accepts any server key. Use it only on a network you trust.
- **Password only.** There's no way to pass a private key in the connection string.
- **One call at a time.** All SFTP storages in the app share one lock. Calls from many goroutines are safe, but they wait for each other.
- `Touch` creates an empty file, or sets the time on an existing one. It keeps the content.
- `Write` does not create missing folders. Call `MkdirAll` first.
- `Write` and `Append` take `string` or `[]byte` only.
- `Mkdir` and `MkdirAll` ignore the permission argument.
- `SetWorkingDir` just stores the new folder. It doesn't check that it exists.
- `CopyFile` and `CopyDir` download each file and upload it again. Big folders take a while.
- `Search` uses simple wildcards, and `*` also matches `/`. It lists everything under the fixed part of the pattern first, then filters.
- `List(path, true)` skips subfolders it can't read, without an error.
- `Stat` returns `file not found` for any error, even a lost connection.
- `SetMetadata` does nothing. `GetMetadata` returns `name`, `size`, `is_dir`, `mode`, and `mod_time` as Unix seconds.
- `FileInfo.Path()` includes the root folder. Use `Name()` and build the relative path yourself before you pass it back into the storage. The `FileInfo` helpers (`Write`, `Remove`, `RemoveDir` and so on) already do this for you.

## Warning: RemoveAll on the root

```go
s.RemoveAll("") // error: refusing to remove the storage root
```

`RemoveAll` with `""`, `"/"`, `"."` or anything that cleans to the root returns an error. Older versions deleted everything and then the root folder itself.

`RemoveAll` also ignores errors on single files inside the folder. It only reports an error if the last step, removing the folder, fails.
