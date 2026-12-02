package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	glob "github.com/ganbarodigital/go_glob"
	"github.com/getevo/evo/v2/lib/storage/lib"
	"github.com/getevo/json"
	"io"
	"io/fs"
	"net/url"
	gopath "path"
	"strings"
)

type Driver struct {
	Dir      string
	name     string
	bucket   string
	key      string
	secret   string
	endpoint string
	region   string
	token    string
	session  *s3.Client
}

func (driver *Driver) SetName(name string) {
	driver.name = name
}

func (driver *Driver) Name() string {
	return driver.name
}

func (driver *Driver) Type() string {
	return "s3"
}

func (driver *Driver) Remove(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	_, err = driver.session.DeleteObject(context.Background(), &s3.DeleteObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
	})
	return err
}

// eachObject calls fn for every object under prefix, following pagination.
func (driver *Driver) eachObject(prefix string, fn func(obj types.Object) error) error {
	p := s3.NewListObjectsV2Paginator(driver.session, &s3.ListObjectsV2Input{
		Bucket: aws.String(driver.bucket),
		Prefix: aws.String(prefix),
	})
	for p.HasMorePages() {
		page, err := p.NextPage(context.Background())
		if err != nil {
			return err
		}
		for _, obj := range page.Contents {
			if err := fn(obj); err != nil {
				return err
			}
		}
	}
	return nil
}

// dirPrefix turns a directory key into a listing prefix ending with "/",
// so "data" does not also match "data2/...".
func dirPrefix(key string) string {
	if key == "" {
		return ""
	}
	return key + "/"
}

// parentDirs returns the directory keys between base (a dirPrefix) and key,
// not including key itself.
func parentDirs(base, key string) []string {
	var dirs []string
	rel := strings.TrimPrefix(key, base)
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' {
			dirs = append(dirs, base+rel[:i])
		}
	}
	return dirs
}

func (driver *Driver) RemoveAll(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	if path == driver.rootKey() {
		return fmt.Errorf("refusing to remove the storage root")
	}
	var prefix = dirPrefix(path)
	return driver.eachObject(path, func(obj types.Object) error {
		if *obj.Key != path && !strings.HasPrefix(*obj.Key, prefix) {
			return nil
		}
		_, err := driver.session.DeleteObject(context.Background(), &s3.DeleteObjectInput{
			Bucket: aws.String(driver.bucket),
			Key:    obj.Key,
		})
		return err
	})
}

func (driver *Driver) List(path string, recursive ...bool) ([]lib.FileInfo, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}
	var prefix = dirPrefix(path)
	var result []lib.FileInfo
	var m = map[string]bool{}
	err = driver.eachObject(prefix, func(obj types.Object) error {
		var key = *obj.Key
		var ignore = strings.HasSuffix(key, "/.ignore")
		if len(recursive) == 0 || !recursive[0] {
			var rel = key[len(prefix):]
			if rel == "" {
				return nil
			}
			if i := strings.Index(rel, "/"); i >= 0 {
				var dir = prefix + rel[:i]
				if !m[dir] {
					m[dir] = true
					result = append(result, driver.withRel(lib.NewFileInfo(dir, 0, 0755, *obj.LastModified, true, nil, driver), dir))
				}
			} else if !ignore {
				result = append(result, driver.withRel(lib.NewFileInfo(key, aws.ToInt64(obj.Size), 0644, *obj.LastModified, false, nil, driver), key))
			}
			return nil
		}
		for _, dir := range parentDirs(prefix, key) {
			if !m[dir] {
				m[dir] = true
				result = append(result, driver.withRel(lib.NewFileInfo(dir, 0, 0755, *obj.LastModified, true, nil, driver), dir))
			}
		}
		if !ignore {
			result = append(result, driver.withRel(lib.NewFileInfo(key, aws.ToInt64(obj.Size), 0644, *obj.LastModified, false, nil, driver), key))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (driver *Driver) Search(match string) ([]lib.FileInfo, error) {
	var parts = strings.Split(match, "*")
	path, err := driver.getRealPath(parts[0])
	if err != nil {
		return nil, err
	}
	globPath, err := driver.getRealPath(match)
	if err != nil {
		return nil, err
	}
	root, err := driver.getRealPath("")
	if err != nil {
		return nil, err
	}
	g := glob.NewGlob(globPath)
	var result []lib.FileInfo
	var m = map[string]bool{}
	err = driver.eachObject(path, func(obj types.Object) error {
		if ok, _ := g.Match(*obj.Key); ok {
			for _, dir := range parentDirs(dirPrefix(root), *obj.Key) {
				if !m[dir] {
					m[dir] = true
					result = append(result, driver.withRel(lib.NewFileInfo(dir, 0, 0755, *obj.LastModified, true, nil, driver), dir))
				}
			}
			result = append(result, driver.withRel(lib.NewFileInfo(*obj.Key, aws.ToInt64(obj.Size), 0644, *obj.LastModified, false, nil, driver), *obj.Key))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

var settings = lib.StorageSettings(`^(?P<proto>s3):\/\/(?P<keyid>[\S\s]+)\:(?P<secret>[\S\s]+)@(?P<endpoint>[a-zA-Z0-9\-\_\.\:]+)\/(?P<bucket>[a-zA-Z0-9\-\_\.]+)(?P<dir>.*)`)

func (driver *Driver) Init(input string) error {
	config, err := settings.Parse(input)
	if err != nil {
		return err
	}
	driver.secret = config["secret"]
	driver.key = config["keyid"]
	driver.endpoint = config["endpoint"]
	driver.Dir = strings.TrimLeft(config["dir"], "/")
	driver.bucket = config["bucket"]

	if v, ok := config["region"]; ok {
		config["region"] = v
	} else {
		config["region"] = "us-east-1"
	}
	driver.region = config["region"]
	var session = s3.NewFromConfig(aws.Config{
		Region:      driver.region,
		Credentials: credentials.NewStaticCredentialsProvider(driver.key, driver.secret, driver.token),
	}, func(o *s3.Options) {
		o.BaseEndpoint = aws.String("https://" + driver.endpoint)
		o.UsePathStyle = true
		// Newer SDKs send CRC checksums by default; many S3-compatible
		// servers reject them. Keep the old behavior.
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})

	driver.session = session
	return nil
}

func (driver *Driver) SetWorkingDir(path string) error {
	driver.Dir = path
	return nil
}

func (driver *Driver) WorkingDir() string {
	return driver.Dir
}

func (driver *Driver) Touch(path string) error {
	key, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	head, err := driver.session.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(key),
	})
	var notFound *types.NotFound
	if errors.As(err, &notFound) {
		return driver.Write(path, "")
	}
	if err != nil {
		return err
	}
	// Copy the object onto itself to bump its mtime; keep content and metadata.
	_, err = driver.session.CopyObject(context.Background(), &s3.CopyObjectInput{
		Key:               aws.String(key),
		CopySource:        aws.String(driver.copySource(key)),
		Bucket:            aws.String(driver.bucket),
		MetadataDirective: types.MetadataDirectiveReplace,
		Metadata:          head.Metadata,
		ContentType:       head.ContentType,
	})
	return err
}

func (driver *Driver) WriteJson(path string, content any) error {
	var b, err = json.Marshal(content)
	if err != nil {
		return err
	}
	return driver.Write(path, b)
}

func (driver *Driver) Append(path string, content any) error {
	b, err := driver.ReadAll(path)
	var notFound *types.NoSuchKey
	if err != nil && !errors.As(err, &notFound) {
		return err
	}
	path, err = driver.getRealPath(path)
	if err != nil {
		return err
	}

	var data *bytes.Reader
	switch v := content.(type) {
	case string:
		data = bytes.NewReader(append(b, []byte(v)...))
	case []byte:
		data = bytes.NewReader(append(b, v...))
	default:
		return fmt.Errorf("invalid content type")
	}

	_, err = driver.session.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
		Body:   data,
	})

	return err
}

func (driver *Driver) SetMetadata(path string, meta lib.Metadata) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	var tmp = map[string]string{}
	for key, _ := range meta {
		if key == "is_dir" || key == "size" || key == "name" || key == "mod_time" || key == "mod" {
			continue
		}
		tmp[key] = fmt.Sprint(meta[key])
	}
	_, err = driver.session.CopyObject(context.Background(), &s3.CopyObjectInput{
		Key:               aws.String(path),
		CopySource:        aws.String(driver.copySource(path)),
		Bucket:            aws.String(driver.bucket),
		MetadataDirective: types.MetadataDirectiveReplace,
		Metadata:          tmp,
	})
	return err
}

func (driver *Driver) GetMetadata(path string) (*lib.Metadata, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}
	object, err := driver.session.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
	})
	if err != nil {
		return nil, err
	}
	var meta = lib.Metadata(object.Metadata)
	if meta == nil {
		meta = lib.Metadata{}
	}
	meta["name"] = gopath.Base(path)
	meta["size"] = fmt.Sprint(aws.ToInt64(object.ContentLength))
	meta["is_dir"] = "false"
	meta["mode"] = "0644"
	meta["mod_time"] = object.LastModified.String()

	return &meta, nil
}

func (driver *Driver) CopyDir(src, dest string) error {
	src, err := driver.getRealPath(src)
	if err != nil {
		return err
	}
	dest, err = driver.getRealPath(dest)
	if err != nil {
		return err
	}
	var srcPrefix, destPrefix = dirPrefix(src), dirPrefix(dest)

	return driver.eachObject(srcPrefix, func(obj types.Object) error {
		var file = (*obj.Key)[len(srcPrefix):]
		_, err := driver.session.CopyObject(context.Background(), &s3.CopyObjectInput{
			Key:               aws.String(destPrefix + file),
			CopySource:        aws.String(driver.copySource(*obj.Key)),
			Bucket:            aws.String(driver.bucket),
			MetadataDirective: types.MetadataDirectiveCopy,
		})
		return err
	})
}

func (driver *Driver) CopyFile(src, dest string) error {
	src, err := driver.getRealPath(src)
	if err != nil {
		return err
	}
	dest, err = driver.getRealPath(dest)
	if err != nil {
		return err
	}

	_, err = driver.session.CopyObject(context.Background(), &s3.CopyObjectInput{
		Key:               aws.String(dest),
		CopySource:        aws.String(driver.copySource(src)),
		Bucket:            aws.String(driver.bucket),
		MetadataDirective: types.MetadataDirectiveCopy,
	})
	return err
}

func (driver *Driver) Stat(path string) (lib.FileInfo, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return lib.FileInfo{}, err
	}
	object, err := driver.session.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
	})
	if err != nil {
		return lib.FileInfo{}, err
	}
	return driver.withRel(lib.NewFileInfo(path, aws.ToInt64(object.ContentLength), 0644, *object.LastModified, false, nil, driver), path), nil

}

func (driver *Driver) IsFileExists(path string) bool {
	path, err := driver.getRealPath(path)
	if err != nil {
		return false
	}
	_, err = driver.session.HeadObject(context.Background(), &s3.HeadObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
	})
	return err == nil
}

func (driver *Driver) IsDirExists(path string) bool {
	path, err := driver.getRealPath(path)
	if err != nil {
		return false
	}

	result, err := driver.session.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket:  aws.String(driver.bucket),
		Prefix:  aws.String(dirPrefix(path)),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return false
	}
	return len(result.Contents) > 0
}

func (driver *Driver) IsDir(path string) bool {
	return driver.IsDirExists(path)
}

func (driver *Driver) ReadAll(path string) ([]byte, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}

	result, err := driver.session.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
	})
	if err != nil {
		return nil, err
	}
	defer result.Body.Close()
	return io.ReadAll(result.Body)
}

func (driver *Driver) ReadAllString(path string) (string, error) {
	var content, err = driver.ReadAll(path)
	return string(content), err
}

func (driver *Driver) Mkdir(path string, perm ...fs.FileMode) error {
	return driver.Write(path+"/.ignore", "")
}

func (driver *Driver) MkdirAll(path string, perm ...fs.FileMode) error {
	return driver.Write(path+"/.ignore", "")
}

func (driver *Driver) Write(path string, content any) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}

	var data *bytes.Reader
	switch v := content.(type) {
	case string:
		data = bytes.NewReader([]byte(v))
	case []byte:
		data = bytes.NewReader(v)
	default:
		return fmt.Errorf("invalid content type")
	}

	_, err = driver.session.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(driver.bucket),
		Key:    aws.String(path),
		Body:   data,
	})

	return err

}

// withRel stores the root-relative path of key in fi, so the FileInfo
// helpers (Write, Remove, ...) resolve it correctly. Path() stays the key.
func (driver *Driver) withRel(fi lib.FileInfo, key string) lib.FileInfo {
	var root = driver.rootKey()
	if root == "" {
		return fi.WithRelPath(key)
	}
	if key == root {
		return fi.WithRelPath(".")
	}
	return fi.WithRelPath(strings.TrimPrefix(key, root+"/"))
}

// rootKey is the working dir as a clean key prefix without slashes at the ends.
func (driver *Driver) rootKey() string {
	return strings.Trim(gopath.Clean("/"+strings.ReplaceAll(driver.Dir, `\`, "/")), "/")
}

// getRealPath joins p onto the working dir as an S3 key. S3 keys always use
// "/", so it uses the path package (not filepath) and rejects any path that
// escapes the working dir.
func (driver *Driver) getRealPath(p string) (string, error) {
	var root = driver.rootKey()
	var key = strings.TrimPrefix(gopath.Join(root, strings.ReplaceAll(p, `\`, "/")), "/")
	if key == "." {
		key = ""
	}
	if root == "" {
		if key == ".." || strings.HasPrefix(key, "../") {
			return "", fmt.Errorf("path %q escapes the storage root", p)
		}
		return key, nil
	}
	if key != root && !strings.HasPrefix(key, root+"/") {
		return "", fmt.Errorf("path %q escapes the storage root", p)
	}
	return key, nil
}

// copySource returns the URL-encoded "bucket/key" that CopyObject requires.
func (driver *Driver) copySource(key string) string {
	parts := strings.Split(driver.bucket+"/"+key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
