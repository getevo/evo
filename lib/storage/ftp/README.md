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
- Always write the full `user:password@host` form. A string the driver can't read makes it panic instead of returning an error.

## Things to know

- **Plain FTP only.** There's no TLS, so the password and files go over the network as plain text.
- **A new connection per call.** Each method dials, logs in, does its work, and quits, with a 5 second timeout. Many small calls are slow. Recursive `List` and `Search` open one connection per folder.
- **No `..` check.** Paths are joined onto the root folder, but `..` can still climb out of it. Clean any path that comes from a user.
- **Touch empties the file.** `Touch` is the same as `Write(path, "")`. On an existing file you lose the content.
- **MkdirAll is not like `mkdir -p`.** It creates each level in turn and stops at the first error. Most servers return an error for a folder that already exists. So `MkdirAll("a/b")` fails when `a` is already there. Create one level at a time with `Mkdir`, or check with `IsDirExists` first.
- `SetWorkingDir("sub")` is relative to the current root and fails if the folder doesn't exist.
- `Stat`, `IsFileExists` and `IsDirExists` list the parent folder and look for the name. They're slower than on other drivers.
- `Write` and `Append` take `string` or `[]byte` only.
- `Mkdir` and `MkdirAll` ignore the permission argument.
- `CopyFile` and `CopyDir` download each file and upload it again. `CopyDir` prints a line to stdout for every folder and file it copies.
- A failed connect or login also prints a line to stdout.
- `Search` uses simple wildcards, and `*` also matches `/`.
- `List(path, true)` skips subfolders it can't read, without an error. `Mode()` is always `0644`.
- `SetMetadata` does nothing. `GetMetadata` returns `name`, `size`, `is_dir`, `mode`, and `mod_time` as Unix seconds.
- `FileInfo.Path()` includes the root folder. Use `Name()` and build the relative path yourself before you pass it back into the storage.

## Warning: RemoveAll on the root

```go
s.RemoveAll("") // deletes everything, then the root folder itself
```

Always check a path before you pass it to `RemoveAll`.
