package filesystem

import (
	"fmt"
	"github.com/getevo/evo/v2/lib/gpath"
	"github.com/getevo/evo/v2/lib/storage/lib"
	"github.com/getevo/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Driver struct {
	Dir  string
	name string
}

func (driver *Driver) SetName(name string) {
	driver.name = name
}

func (driver *Driver) Name() string {
	return driver.name
}

func (driver *Driver) Type() string {
	return "fs"
}

func (driver *Driver) Remove(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (driver *Driver) RemoveAll(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	// check the resolved path, so "", "/" and "../data" (data being the
	// root) are all caught
	if root, err := filepath.Abs(driver.Dir); err != nil {
		return err
	} else if rel, err := filepath.Rel(root, path); err != nil || rel == "." {
		return fmt.Errorf("refusing to remove the storage root")
	}
	return os.RemoveAll(path)
}

func (driver *Driver) List(path string, recursive ...bool) ([]lib.FileInfo, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}
	if len(recursive) == 0 || recursive[0] == false {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		list, err := f.Readdir(-1)
		f.Close()
		if err != nil {
			return nil, err
		}

		var finfo []lib.FileInfo
		for _, item := range list {
			finfo = append(finfo, driver.newFileInfo(path+"/"+item.Name(), item))
		}
		return finfo, nil
	}

	var result []lib.FileInfo
	err = filepath.Walk(path, func(path string, item os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		result = append(result, driver.newFileInfo(path, item))
		return nil
	})
	return result, err
}

func (driver *Driver) Search(match string) ([]lib.FileInfo, error) {
	var result []lib.FileInfo
	match, err := driver.getRealPath(match)
	if err != nil {
		return result, err
	}
	files, err := filepath.Glob(match)
	if err != nil {
		return result, err
	}
	for _, item := range files {
		f, err := os.Stat(item)
		if err != nil {
			return result, err
		}
		result = append(result, driver.newFileInfo(filepath.Clean(item), f))
	}
	return result, err
}

var settings = lib.StorageSettings(`(^(?P<proto>[a-zA-Z]+)://(?P<dir>.*))`)

func (driver *Driver) Init(input string) error {
	var params, err = settings.Parse(input)
	if err != nil {
		return err
	}
	return driver.SetWorkingDir(params["dir"])
}

// SetWorkingDir sets the storage root. An absolute path is used as is; a
// relative path is resolved against the current working dir (or the process
// CWD when none is set yet). It is not confined to the current working dir.
func (driver *Driver) SetWorkingDir(path string) error {
	if !filepath.IsAbs(path) {
		path = filepath.Join(driver.Dir, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if !gpath.IsDir(path) {
		return fmt.Errorf("invalid dir %s", path)
	}
	driver.Dir = path
	return nil
}

func (driver *Driver) WorkingDir() string {
	return driver.Dir
}

func (driver *Driver) Touch(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	_, err = os.Stat(path)
	if os.IsNotExist(err) {
		file, err := os.Create(path)
		if err != nil {
			return err
		}
		defer file.Close()
	} else {
		currentTime := time.Now().Local()
		err = os.Chtimes(path, currentTime, currentTime)
		if err != nil {
			return err
		}
	}
	return nil
}

func (driver *Driver) WriteJson(path string, content any) error {
	var b, err = json.Marshal(content)
	if err != nil {
		return err
	}
	return driver.Write(path, b)
}

func (driver *Driver) Append(path string, content any) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	return gpath.Append(path, content)
}

func (driver *Driver) SetMetadata(path string, meta lib.Metadata) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	return nil
}

func (driver *Driver) GetMetadata(path string) (*lib.Metadata, error) {
	var meta = lib.Metadata{}
	var stat, err = driver.Stat(path)
	if err != nil {
		return nil, err
	}
	meta["name"] = stat.Name()
	meta["size"] = fmt.Sprint(stat.Size())
	meta["is_dir"] = fmt.Sprint(stat.IsDir())
	meta["mode"] = stat.Mode().String()
	meta["mod_time"] = fmt.Sprint(stat.ModTime().Unix())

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
	return gpath.CopyDir(src, dest)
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
	return gpath.CopyFile(src, dest)
}

func (driver *Driver) Stat(path string) (lib.FileInfo, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return lib.FileInfo{}, err
	}
	stat, err := os.Stat(path)
	if err != nil {
		return lib.FileInfo{}, err
	}
	return driver.newFileInfo(path, stat), nil
}

func (driver *Driver) IsFileExists(path string) bool {
	path, err := driver.getRealPath(path)
	if err != nil {
		return false
	}
	return gpath.IsFileExist(path)
}

func (driver *Driver) IsDirExists(path string) bool {
	path, err := driver.getRealPath(path)
	if err != nil {
		return false
	}
	return gpath.IsDirExist(path)
}

func (driver *Driver) IsDir(path string) bool {
	path, err := driver.getRealPath(path)
	if err != nil {
		return false
	}
	return gpath.IsDir(path)
}

func (driver *Driver) ReadAll(path string) ([]byte, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}
	return gpath.ReadFile(path)
}

func (driver *Driver) ReadAllString(path string) (string, error) {
	var content, err = driver.ReadAll(path)
	return string(content), err
}

func (driver *Driver) Mkdir(path string, perm ...fs.FileMode) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	if len(perm) == 0 {
		perm = []fs.FileMode{0755}
	}
	return os.Mkdir(path, perm[0])
}

func (driver *Driver) MkdirAll(path string, perm ...fs.FileMode) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	if len(perm) == 0 {
		perm = []fs.FileMode{0755}
	}
	return os.MkdirAll(path, perm[0])
}

func (driver *Driver) Write(path string, content any) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	// check the type first: gpath.Write truncates the file before it checks.
	switch content.(type) {
	case string, []byte:
	default:
		return fmt.Errorf("invalid content type")
	}
	return gpath.Write(path, content)
}

// newFileInfo builds a FileInfo for the real path full. Path() stays the full
// path; the FileInfo helpers use the path relative to the working dir.
func (driver *Driver) newFileInfo(full string, item os.FileInfo) lib.FileInfo {
	var fi = lib.NewFileInfo(full, item.Size(), item.Mode(), item.ModTime(), item.IsDir(), item.Sys(), driver)
	if root, err := filepath.Abs(driver.Dir); err == nil {
		if rel, err := filepath.Rel(root, full); err == nil {
			fi = fi.WithRelPath(filepath.ToSlash(rel))
		}
	}
	return fi
}

// getRealPath joins path onto the working dir and rejects any result that
// escapes it (e.g. "../x" or "a/../../x").
func (driver *Driver) getRealPath(path string) (string, error) {
	root, err := filepath.Abs(driver.Dir)
	if err != nil {
		return "", err
	}
	var full = filepath.Join(root, path)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes the storage root", path)
	}
	return full, nil
}
