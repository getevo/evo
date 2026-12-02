package lib

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
)

type Driver interface {
	Init(params string) error
	SetWorkingDir(path string) error
	WorkingDir() string
	Touch(path string) error
	WriteJson(path string, content any) error
	Write(path string, content any) error
	Append(path string, content any) error
	SetMetadata(path string, meta Metadata) error
	GetMetadata(path string) (*Metadata, error)
	CopyDir(src, dest string) error
	CopyFile(src, dest string) error
	Stat(path string) (FileInfo, error)
	IsFileExists(path string) bool
	IsDirExists(path string) bool
	IsDir(path string) bool
	ReadAll(path string) ([]byte, error)
	ReadAllString(path string) (string, error)
	Mkdir(path string, perm ...fs.FileMode) error
	MkdirAll(path string, perm ...fs.FileMode) error
	Remove(path string) error
	RemoveAll(path string) error
	List(path string, recursive ...bool) ([]FileInfo, error)
	Search(match string) ([]FileInfo, error)
	Name() string
	SetName(name string)
	Type() string
}

type FileInfo struct {
	path    string
	rel     string // path relative to the storage root, used by the helpers below
	size    int64
	mode    fs.FileMode
	modTime time.Time
	isDir   bool
	sys     any
	storage Driver
}

func (f FileInfo) Name() string {
	return filepath.Base(f.path)
}

func (f FileInfo) Dir() string {
	if f.isDir {
		return f.path
	}
	return filepath.Dir(f.path)
}

func (f FileInfo) Path() string {
	return f.path
}

func (f FileInfo) Extension() string {
	return filepath.Ext(f.path)
}

func (f FileInfo) Size() int64 {
	return f.size
}

func (f FileInfo) Mode() fs.FileMode {
	return f.mode
}

func (f FileInfo) ModTime() time.Time {
	return f.modTime
}

func (f FileInfo) IsDir() bool {
	return f.isDir
}

func (f FileInfo) Sys() any {
	return f.sys
}

func (f FileInfo) Append(content any) error {
	if f.IsDir() {
		return fmt.Errorf("cant write on directory")
	}
	return f.storage.Append(f.target(), content)
}

func (f FileInfo) Write(content any) error {
	if f.IsDir() {
		return fmt.Errorf("cant write on directory")
	}
	return f.storage.Write(f.target(), content)
}

func (f FileInfo) Remove() error {
	if f.IsDir() {
		return fmt.Errorf("cant delete a directory")
	}
	return f.storage.Remove(f.target())
}

func (f FileInfo) RemoveDir() error {
	if !f.IsDir() {
		return fmt.Errorf("cant remove dir a file")
	}
	return f.storage.RemoveAll(f.target())
}

func (f FileInfo) Touch() error {
	if f.IsDir() {
		return fmt.Errorf("cant touch a dir")
	}
	return f.storage.Touch(f.target())
}

// WithRelPath returns a copy of f that remembers its path relative to the
// storage root. Drivers call it so Write, Append, Remove, RemoveDir and Touch
// on a FileInfo hit the right file. Path() is not changed.
func (f FileInfo) WithRelPath(rel string) FileInfo {
	f.rel = rel
	return f
}

// target is the path the helpers pass back to the driver.
func (f FileInfo) target() string {
	if f.rel != "" {
		return f.rel
	}
	return f.path
}

func NewFileInfo(path string, size int64, mode fs.FileMode, modTime time.Time, isDir bool, sys any, storage Driver) FileInfo {
	return FileInfo{
		path:    path,
		size:    size,
		mode:    mode,
		modTime: modTime,
		isDir:   isDir,
		sys:     sys,
		storage: storage,
	}
}
