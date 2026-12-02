package ftp

import (
	"bytes"
	"fmt"
	glob "github.com/ganbarodigital/go_glob"
	"github.com/getevo/evo/v2/lib/storage/lib"
	"github.com/getevo/json"
	ftp "github.com/jlaffaye/ftp"
	"io/fs"
	gopath "path"
	"path/filepath"
	"strings"
	"time"
)

type Driver struct {
	Dir      string
	name     string
	host     string
	username string
	password string
}

func (driver *Driver) SetName(name string) {
	driver.name = name
}

func (driver *Driver) Name() string {
	return driver.name
}

func (driver *Driver) Type() string {
	return "ftp"
}

func (driver *Driver) Remove(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	connection, err := driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return err
	}
	return connection.Delete(path)
}

func (driver *Driver) RemoveAll(path string) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	if root, _ := driver.getRealPath(""); path == root {
		return fmt.Errorf("refusing to remove the storage root")
	}
	connection, err := driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return err
	}

	return connection.RemoveDirRecur(path)
}

func (driver *Driver) List(path string, recursive ...bool) ([]lib.FileInfo, error) {
	var relative = path
	var result []lib.FileInfo
	path, err := driver.getRealPath(path)
	if err != nil {
		return result, err
	}
	connection, err := driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return result, err
	}

	list, err := connection.List(path)

	if err != nil {
		return result, err
	}

	for _, item := range list {
		// some servers (pure-ftpd) list "." and ".."; recursing into them never ends
		if item.Name == "." || item.Name == ".." {
			continue
		}
		result = append(result, lib.NewFileInfo(path+"/"+item.Name, int64(item.Size), 0644, item.Time, item.Type == ftp.EntryTypeFolder, nil, driver).WithRelPath(gopath.Join(relative, item.Name)))

		if item.Type == ftp.EntryTypeFolder && len(recursive) > 0 && recursive[0] == true {
			var items, _ = driver.List(relative+"/"+item.Name, true)
			result = append(result, items...)
		}
	}
	return result, err
}

func (driver *Driver) Search(match string) ([]lib.FileInfo, error) {
	var result []lib.FileInfo
	globPath, err := driver.getRealPath(match)
	if err != nil {
		return result, err
	}
	g := glob.NewGlob(globPath)
	var parts = strings.Split(match, "*")
	files, err := driver.List(parts[0], true)
	if err != nil {
		return result, err
	}
	for idx, _ := range files {
		if ok, _ := g.Match(files[idx].Path()); ok {
			result = append(result, files[idx])
		}
	}
	return result, err
}

var settings = lib.StorageSettings(`^(?P<proto>ftp):\/\/(?P<username>[\S\s]+)\:(?P<password>[\S\s]+)@(?P<host>[a-zA-Z0-9\-\_\.\:]+)(\/(?P<dir>[a-zA-Z0-9\-\_\.\/]*)){0,1}`)

func (driver *Driver) Init(input string) error {
	var params, err = settings.Parse(input)
	if err != nil {
		return err
	}
	driver.username = params["username"]
	driver.password = params["password"]
	if !strings.Contains(params["host"], ":") {
		params["host"] += ":21"
	}
	driver.host = params["host"]

	return driver.SetWorkingDir(params["dir"])
}

// SetWorkingDir changes the storage root. The path is joined onto the current
// one and, like the filesystem driver, is not confined to it.
func (driver *Driver) SetWorkingDir(path string) error {
	// Clean turns "" into "." so the server gets "CWD ." and not "CWD "
	path = gopath.Clean(gopath.Join(driver.Dir, strings.ReplaceAll(path, `\`, "/")))
	var conn, err = driver.getConnection()
	defer driver.Close(conn)
	if err != nil {
		return err
	}
	err = conn.ChangeDir(path)
	if err != nil {
		return err
	}
	driver.Dir, err = conn.CurrentDir()
	return err
}

func (driver *Driver) WorkingDir() string {
	return driver.Dir
}

// Touch creates an empty file if it does not exist. On an existing file it
// keeps the content and sets the modified time when the server supports
// MFMT (or writable MDTM); otherwise it does nothing.
func (driver *Driver) Touch(path string) error {
	real, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	if !driver.IsFileExists(path) {
		return driver.Write(path, "")
	}
	conn, err := driver.getConnection()
	defer driver.Close(conn)
	if err != nil {
		return err
	}
	if !conn.IsSetTimeSupported() {
		return nil
	}
	return conn.SetTime(real, time.Now())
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
	connection, err := driver.getConnection()
	defer driver.Close(connection)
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
	return connection.Append(path, data)
}

func (driver *Driver) SetMetadata(path string, meta lib.Metadata) error {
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
	var relDest = dest
	src, err := driver.getRealPath(src)
	if err != nil {
		return err
	}
	dest, err = driver.getRealPath(dest)
	if err != nil {
		return err
	}
	driver.MkdirAll(relDest)

	c1, err := driver.getConnection()
	defer driver.Close(c1)
	if err != nil {
		return err
	}
	c2, err := driver.getConnection()
	defer driver.Close(c2)
	if err != nil {
		return err
	}

	c3, err := driver.getConnection()
	defer driver.Close(c3)
	if err != nil {
		return err
	}

	var walker = c1.Walk(src)
	for walker.Next() {
		t := walker.Stat().Type
		if t == ftp.EntryTypeFolder {
			c2.MakeDir(dest + walker.Path()[len(src):])
		} else if t == ftp.EntryTypeFile {

			stream, err := c3.Retr(walker.Path())
			if err != nil {
				return err
			}
			err = c2.Stor(dest+walker.Path()[len(src):], stream)
			stream.Close()
			if err != nil {
				return err
			}

		}
	}

	return nil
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

	c1, err := driver.getConnection()
	defer driver.Close(c1)
	if err != nil {
		return err
	}
	c2, err := driver.getConnection()
	defer driver.Close(c2)
	if err != nil {
		return err
	}
	stream, err := c1.Retr(src)
	if err != nil {
		return err
	}

	err = c2.Stor(dest, stream)
	stream.Close()
	if err != nil {
		return err
	}
	return nil

}

func (driver *Driver) Stat(path string) (lib.FileInfo, error) {
	if _, err := driver.getRealPath(path); err != nil {
		return lib.FileInfo{}, err
	}
	var dir = filepath.Dir(path)
	var base = filepath.Base(path)
	var ls, _ = driver.List(dir, false)
	for _, item := range ls {
		if item.Name() == base {
			return item, nil
		}
	}
	return lib.FileInfo{}, fmt.Errorf("file not found")
}

func (driver *Driver) IsFileExists(path string) bool {
	if _, err := driver.getRealPath(path); err != nil {
		return false
	}
	var dir = filepath.Dir(path)
	var base = filepath.Base(path)
	var ls, _ = driver.List(dir, false)
	for _, item := range ls {

		if item.Name() == base && !item.IsDir() {
			return true
		}
	}
	return false
}

func (driver *Driver) IsDirExists(path string) bool {
	if _, err := driver.getRealPath(path); err != nil {
		return false
	}
	var dir = filepath.Dir(path)
	var base = filepath.Base(path)
	var ls, _ = driver.List(dir, false)
	for _, item := range ls {
		if item.Name() == base && item.IsDir() {
			return true
		}
	}
	return false
}

func (driver *Driver) IsDir(path string) bool {
	return driver.IsDirExists(path)
}

func (driver *Driver) ReadAll(path string) ([]byte, error) {
	path, err := driver.getRealPath(path)
	if err != nil {
		return nil, err
	}
	connection, err := driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return nil, err
	}

	stream, err := connection.Retr(path)
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	buf.ReadFrom(stream)
	stream.Close()
	return buf.Bytes(), nil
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
	connection, err := driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return err
	}
	return connection.MakeDir(path)

}

// MkdirAll creates path and any missing parents. Folders that already
// exist are fine.
func (driver *Driver) MkdirAll(path string, perm ...fs.FileMode) error {
	if _, err := driver.getRealPath(path); err != nil {
		return err
	}
	var connection, err = driver.getConnection()
	defer driver.Close(connection)
	if err != nil {
		return err
	}
	// Clean with a leading "/" so the parts are relative to the root;
	// the check above already rejected paths that climb out of it.
	var relative = strings.TrimPrefix(gopath.Clean("/"+strings.ReplaceAll(path, `\`, "/")), "/")
	if relative == "" {
		return nil
	}
	var build = ""
	for _, item := range strings.Split(relative, "/") {
		build += "/" + item
		p, err := driver.getRealPath(build)
		if err != nil {
			return err
		}
		if err := connection.MakeDir(p); err != nil {
			// MakeDir fails on a folder that already exists; that is fine.
			if connection.ChangeDir(p) != nil {
				return err
			}
		}
	}
	return nil
}

func (driver *Driver) Write(path string, content any) error {
	path, err := driver.getRealPath(path)
	if err != nil {
		return err
	}
	conn, err := driver.getConnection()
	defer driver.Close(conn)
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
	return conn.Stor(path, data)
}

// getRealPath joins path onto the working dir and rejects any result that
// escapes it (e.g. "../x" or "a/../../x").
func (driver *Driver) getRealPath(path string) (string, error) {
	return lib.ResolvePath(driver.Dir, path)
}

func (driver *Driver) getConnection() (*ftp.ServerConn, error) {
	c, err := ftp.Dial(driver.host, ftp.DialWithDisabledEPSV(true), ftp.DialWithTimeout(5*time.Second))
	if err != nil {
		return nil, err
	}
	err = c.Login(driver.username, driver.password)
	if err != nil {
		c.Quit()
		return nil, err
	}

	return c, nil
}

func (driver *Driver) Close(connection *ftp.ServerConn) {
	if connection != nil {
		connection.Quit()
		connection = nil
	}
}
