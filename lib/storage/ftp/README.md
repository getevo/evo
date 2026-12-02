# ftp driver

Stores files on a plain FTP server. It logs in with a user name and password. For the shared API, see [../README.md](../README.md).

```go
_, err := storage.NewStorageInstance("legacy", "ftp://feed:s3cret@ftp.example.com:21/incoming")
if err != nil {
	log.Fatal(err)
}
s := storage.GetStorage("legacy")

s.Write("orders.csv", csvBytes)
text, err := s.ReadAllString("orders.csv")
```

## Connection string

```
ftp://<user>:<password>@<host>[:<port>][/<folder>]
```

| Example | Root folder |
|---|---|
| `ftp://u:p@host` | the folder you land in after login |
| `ftp://u:p@host/incoming` | `incoming` inside that folder |
| `ftp://u:p@host//srv/ftp` | `/srv/ftp` (note the two slashes) |

Some rules:

- The port is `21` if you leave it out.
- The folder must exist. The driver logs in, changes into it, and saves the full path the server reports.
- The folder can use only letters, digits, `-`, `_`, `.` and `/`. If it has a space or any other character, the folder is cut off there without an error.
- The password can't contain `:` or `?`. Nothing is URL-decoded.
- A string the driver can't read returns an error.

## Things to know

- **Plain FTP only.** There's no TLS, so the password and files go over the network as plain text.
- **A new connection per call.** Each method dials, logs in, does its work, and quits, with a 5 second timeout. Many small calls are slow. Recursive `List` and `Search` open one connection per folder.
- **`..` is checked.** A path that climbs out of the root folder returns `path "../x" escapes the storage root`. The `Is...` methods return `false`.
- **Touch keeps the content.** On a missing file it writes an empty one. On an existing file it sets the time with `MFMT` (or `MDTM`) if the server has it. If not, it does nothing.
- `MkdirAll` works like `mkdir -p`. Folders that already exist are fine.
- `SetWorkingDir("sub")` is relative to the current root and fails if the folder doesn't exist. It is not limited to the current root, so `..` works here on purpose.
- `Stat`, `IsFileExists` and `IsDirExists` list the parent folder and look for the name. They're slower than on other drivers.
- `Write` and `Append` take `string` or `[]byte` only.
- `Mkdir` and `MkdirAll` ignore the permission argument.
- `CopyFile` and `CopyDir` download each file and upload it again.
- `Search` uses simple wildcards, and `*` also matches `/`.
- `List(path, true)` skips subfolders it can't read, without an error. `Mode()` is always `0644`.
- `SetMetadata` does nothing. `GetMetadata` returns `name`, `size`, `is_dir`, `mode`, and `mod_time` as Unix seconds.
- `FileInfo.Path()` includes the root folder. Use `Name()` and build the relative path yourself before you pass it back into the storage. The `FileInfo` helpers (`Write`, `Remove`, `RemoveDir` and so on) already do this for you.

## Warning: RemoveAll on the root

```go
s.RemoveAll("") // error: refusing to remove the storage root
```

`RemoveAll` with `""`, `"/"`, `"."` or anything that cleans to the root returns an error. Older versions deleted everything and then the root folder itself.
