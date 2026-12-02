# s3 driver

Stores files in an S3 bucket. It works with AWS S3 and with S3-compatible servers like MinIO, Ceph or DigitalOcean Spaces. For the shared API, see [../README.md](../README.md).

```go
_, err := storage.NewStorageInstance("media",
	"s3://AKIAEXAMPLE:SECRET@s3.eu-west-1.amazonaws.com/my-bucket/uploads?region=eu-west-1")
if err != nil {
	log.Fatal(err)
}
s := storage.GetStorage("media")

s.Write("avatars/7.png", pngBytes) // key: uploads/avatars/7.png
```

## Connection string

```
s3://<key>:<secret>@<host>/<bucket>[/<prefix>][?region=<region>]
```

| Part | Example | Notes |
|---|---|---|
| key | `AKIAEXAMPLE` | access key ID |
| secret | `wJalr/K7MDENG+bPxRfi` | `/` and `+` are fine |
| host | `s3.eu-west-1.amazonaws.com`, `minio.local:9000` | letters, digits, `.`, `-`, `_`, `:` |
| bucket | `my-bucket` | |
| prefix | `uploads/2026` | optional. All paths go under it |
| region | `?region=eu-west-1` | optional. Default `us-east-1` |

Some rules:

- The driver always uses `https://<host>`. A plain-http server (like a local MinIO without TLS) won't work.
- It uses path-style URLs (`https://host/bucket/key`), so it works with most S3-compatible servers.
- The secret can't contain `:` or `?`. Nothing is URL-decoded, so encoding them doesn't help.
- It doesn't connect when you create it. A wrong key or host shows up on the first real call.

## Paths are relative to the prefix

If the prefix is `uploads`, then `s.Write("a.txt", ...)` writes the key `uploads/a.txt`. A leading `/` still means the prefix.

```go
s.Write("a.txt", "x")      // uploads/a.txt
s.Write("/a.txt", "x")     // uploads/a.txt
s.ReadAll("../secret.txt") // error: path "../secret.txt" escapes the storage root
```

A path that climbs out of the prefix with `..` is rejected. With no prefix, a path that climbs above the bucket is rejected too.

`SetWorkingDir` changes the prefix. It doesn't check anything, it just stores the new value.

## Folders

S3 has no real folders, only keys with `/` in them. The driver treats `data/` as a folder.

- `"data"` only matches keys under `data/`. It never matches `data2/...`. This holds for `List`, `RemoveAll`, `CopyDir` and `IsDirExists`.
- `Mkdir("images")` and `MkdirAll("images")` write an empty marker object `images/.ignore`. So the empty folder shows up in `List`. `List` hides the marker file itself.
- `IsDirExists("images")` is true when at least one key starts with `images/`.
- `Stat` works on files only. On a folder it returns an error. Use `IsDir` for folders.
- You don't need to create a folder before `Write`.

```go
s.Mkdir("empty")
files, _ := s.List("") // has "uploads/empty" with IsDir() == true
```

## Listing

`List` and `Search` follow S3 paging, so there's no 1000-file limit. Each 1000 keys is one more request, so a huge folder is still slow.

`Path()` on each result is the full key, prefix included (`uploads/images/a.png`). Use `Name()` and build the relative path yourself before you pass it back into the storage. The `FileInfo` helpers (`Write`, `Remove`, `RemoveDir` and so on) already do this for you.

`Search` uses simple wildcards, and `*` also matches `/`. So `images/*.png` finds `images/2026/a.png` too. Matching folders are added to the result as well. A pattern like `images/*` may also return the `.ignore` marker files.

## Touch, Append and copies

- `Touch` on a missing key writes an empty object. On an existing key it copies the object onto itself, so the content and your metadata stay and only the time changes.
- `Append` reads the whole object, adds your data, and uploads it again. That's fine for small files but slow for big ones. If the key is missing it creates it.
- `CopyFile` and `CopyDir` copy on the server side. Keys with spaces or special characters work.

## Metadata

S3 is the only driver that stores your own keys.

```go
err := s.SetMetadata("a.pdf", lib.Metadata{"owner": "sara", "source": "upload"})

meta, err := s.GetMetadata("a.pdf")
fmt.Println((*meta)["owner"]) // sara
```

`SetMetadata` replaces all your custom keys on the object. It doesn't merge with the old ones. It skips `name`, `size`, `is_dir`, `mod_time` and `mod`. It doesn't skip `mode`, so if you pass back the map you got from `GetMetadata`, `mode` gets saved as a custom key.

`GetMetadata` adds `name`, `size`, `is_dir` (always `"false"`), `mode` (always `"0644"`) and `mod_time`. Here `mod_time` is a date string, not Unix seconds like the other drivers.

## Warning: RemoveAll on the root

```go
s.RemoveAll("") // error: refusing to remove the storage root
```

`RemoveAll` with `""`, `"/"`, `"."` or anything that cleans to the root returns an error. Older versions deleted every key under the prefix here, or every object in the bucket with no prefix.

## Other limits

- `Write` and `Append` take `string` or `[]byte` only. No content type is set on upload.
- `Mkdir` ignores the permission argument.
- `FileInfo.Mode()` is always `0644` for files and `0755` for folders.
