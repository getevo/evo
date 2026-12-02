package gpath

import (
	"github.com/getevo/json"
	"os"
	"sync"
	"time"
)

var DefaultTimeout = 2 * time.Second

// file fields are guarded by mu: the timeout goroutine and the methods both use them.
type file struct {
	mu         sync.Mutex
	timeout    time.Duration
	lastaccess int64
	fp         *os.File
	mode       int
	closed     bool
	path       string
	observer   bool
	tests      string
}

// Open opens a file
func Open(path string) (*file, error) {
	f := file{timeout: DefaultTimeout, path: path}
	var err error
	if !IsFileExist(path) {
		f.fp, err = os.Create(path)
	} else {
		f.mode = os.O_RDWR
		f.fp, err = os.OpenFile(path, f.mode, 0644)
	}
	if err != nil {
		return &f, err
	}

	f.setLastAccess()
	f.initTimeout()
	return &f, nil
}

// SetLastAccess sets last access time of a file
func (f *file) SetLastAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setLastAccess()
}

func (f *file) setLastAccess() {
	f.lastaccess = time.Now().UnixNano()
}

// access must be called with f.mu held.
func (f *file) access(mode int) error {
	var err error
	f.initTimeout()
	if mode != f.mode {
		f.mode = mode
		if !f.closed {
			f.close()
		}
	}
	if f.closed {
		f.fp, err = os.OpenFile(f.path, f.mode, 0644)
		if err != nil {
			return err
		}
		// Without this every later call reopened the file and leaked a handle.
		f.closed = false
	}
	f.setLastAccess()
	return nil
}

// WriteString writes string to file
func (f *file) WriteString(v string) error {
	return f.Write([]byte(v))
}

// WriteJson take struct and write to file as json
func (f *file) WriteJson(v any, pretty bool) error {
	if pretty {
		b, err := json.MarshalIndent(v, "", "    ")
		if err != nil {
			return err
		}
		return f.Write(b)
	}

	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	return f.Write(b)
}

// Write writes bytes to file
func (f *file) Write(v []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.access(os.O_RDWR); err != nil {
		return err
	}
	f.truncate()
	_, err := f.fp.Write(v)
	return err
}

// Append appends bytes to file
func (f *file) Append(v []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.access(os.O_APPEND | os.O_WRONLY); err != nil {
		return err
	}
	_, err := f.fp.Write(v)
	return err
}

// AppendString appends string to file
func (f *file) AppendString(v string) error {
	return f.Append([]byte(v))
}

// ReadAll read file to bytes
func (f *file) ReadAll() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.access(os.O_RDWR); err != nil {
		return []byte{}, err
	}

	fileinfo, err := f.fp.Stat()
	if err != nil {
		return []byte{}, err
	}
	filesize := fileinfo.Size()

	buffer := make([]byte, filesize)
	f.fp.Seek(0, 0)
	_, err = f.fp.Read(buffer)
	return buffer, err
}

// ReadAllString read file to string
func (f *file) ReadAllString() (string, error) {
	b, err := f.ReadAll()
	return string(b), err
}

// UnmarshalJson read file and parse as json
func (f *file) UnmarshalJson(v any) error {
	b, err := f.ReadAll()
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Truncate empty the file
func (f *file) Truncate() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.truncate()
}

func (f *file) truncate() error {
	if err := f.access(os.O_RDWR); err != nil {
		return err
	}
	err := f.fp.Truncate(0)
	if err != nil {
		return err
	}
	_, err = f.fp.Seek(0, 0)
	return err
}

// SetTimeout closes the file if not being modified after duration
func (f *file) SetTimeout(d time.Duration) {
	f.mu.Lock()
	f.timeout = d
	f.mu.Unlock()
}

// Close releases file resources
func (f *file) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.close()
}

func (f *file) close() {
	f.fp.Close()
	f.closed = true
}

func (f *file) setObserver(v bool) {
	f.mu.Lock()
	f.observer = v
	f.mu.Unlock()
}

// initTimeout starts the idle-close watcher if none is running.
// It must be called with f.mu held; the watcher never sleeps while holding it.
func (f *file) initTimeout() {
	if f.observer {
		return
	}
	f.observer = true
	timeout := f.timeout
	go func() {
		for {
			time.Sleep(timeout)
			f.mu.Lock()
			timeout = f.timeout
			if timeout == 0 || f.closed {
				f.observer = false
				f.mu.Unlock()
				return
			}
			if time.Now().UnixNano()-f.lastaccess > int64(timeout) {
				f.close()
				f.observer = false
				f.mu.Unlock()
				return
			}
			f.mu.Unlock()
		}
	}()
}
