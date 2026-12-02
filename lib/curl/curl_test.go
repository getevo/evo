package curl

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/memo"
)

// fakeCache is a minimal memo.Interface that round-trips values through JSON.
type fakeCache struct {
	memo.Interface
	mu   sync.Mutex
	data map[string][]byte
}

func newFakeCache() *fakeCache { return &fakeCache{data: map[string][]byte{}} }

func (f *fakeCache) Name() string { return "fake" }

func (f *fakeCache) Set(key string, value any, params ...any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.data[key] = b
	f.mu.Unlock()
	return nil
}

func (f *fakeCache) Get(key string, out any, params ...any) bool {
	f.mu.Lock()
	b, ok := f.data[key]
	f.mu.Unlock()
	if !ok {
		return false
	}
	return json.Unmarshal(b, out) == nil
}

func (f *fakeCache) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ks []string
	for k := range f.data {
		ks = append(ks, k)
	}
	return ks
}

func TestCacheHitDoesNotPanic(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, "hello")
	}))
	defer srv.Close()

	c := Cache{Duration: time.Minute, Interface: newFakeCache()}
	r := New()
	if _, err := r.Get(srv.URL, c); err != nil {
		t.Fatal(err)
	}
	resp, err := r.Get(srv.URL, c)
	if err != nil {
		t.Fatal(err)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("expected 1 server hit, got %d", n)
	}
	if resp.Status() != http.StatusCreated {
		t.Fatalf("status = %d", resp.Status())
	}
	if resp.Header("X-Test") != "yes" {
		t.Fatalf("header = %q", resp.Header("X-Test"))
	}
	if resp.String() != "hello" {
		t.Fatalf("body = %q", resp.String())
	}
	_ = resp.Dump()
	_ = fmt.Sprint(resp)
	_ = fmt.Sprintf("%+v", resp)
}

func TestCacheNilDriverDoesNotPanic(t *testing.T) {
	if memo.DefaultDriver() != nil {
		t.Skip("default memo driver registered")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	resp, err := New().Get(srv.URL, Cache{Duration: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if resp.String() != "ok" {
		t.Fatalf("body = %q", resp.String())
	}
}

func TestCacheKeyIncludesAuth(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		io.WriteString(w, r.Header.Get("Authorization")+"|"+r.Header.Get("Cookie"))
	}))
	defer srv.Close()

	fc := newFakeCache()
	c := Cache{Duration: time.Minute, Interface: fc}
	r := New()
	get := func(v ...any) string {
		resp, err := r.Get(srv.URL, append(v, c)...)
		if err != nil {
			t.Fatal(err)
		}
		return resp.String()
	}

	a := get(BearerAuth{Token: "alice"})
	b := get(BearerAuth{Token: "bob"})
	if a == b {
		t.Fatalf("different tokens got same response: %q", a)
	}
	if got := get(BearerAuth{Token: "alice"}); got != a {
		t.Fatalf("same token: got %q want %q", got, a)
	}
	ca := get(&http.Cookie{Name: "s", Value: "1"})
	cb := get(&http.Cookie{Name: "s", Value: "2"})
	if ca == cb {
		t.Fatalf("different cookies got same response: %q", ca)
	}
	if n := atomic.LoadInt32(&hits); n != 4 {
		t.Fatalf("expected 4 server hits, got %d", n)
	}
	for _, k := range fc.keys() {
		if strings.Contains(k, "alice") || strings.Contains(k, "bob") {
			t.Fatalf("raw credential in cache key: %q", k)
		}
	}
}

func settleGoroutines(max int) int {
	n := runtime.NumGoroutine()
	for i := 0; i < 100 && n > max; i++ {
		time.Sleep(20 * time.Millisecond)
		n = runtime.NumGoroutine()
	}
	return n
}

func TestMultipartFailedUploadNoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	big := strings.Repeat("x", 1<<20)
	for i := 0; i < 5; i++ {
		_, err := New().Post("http://127.0.0.1:1/upload", ctx, FileUpload{
			FileName:  "a.txt",
			FieldName: "f",
			File:      io.NopCloser(strings.NewReader(big)),
		})
		if err == nil {
			t.Fatal("expected error")
		}
	}
	if after := settleGoroutines(before); after > before {
		t.Fatalf("goroutine leak: before=%d after=%d", before, after)
	}
}

func TestMultipartUploadWorks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		f, _, err := r.FormFile("f")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		b, _ := io.ReadAll(f)
		io.WriteString(w, r.FormValue("k")+":"+string(b))
	}))
	defer srv.Close()
	resp, err := New().Post(srv.URL, Param{"k": "v"}, FileUpload{
		FileName: "a.txt", FieldName: "f", File: io.NopCloser(strings.NewReader("data")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.String() != "v:data" {
		t.Fatalf("body = %q", resp.String())
	}
}

func TestTimeoutReusesConnections(t *testing.T) {
	var conns int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	srv.Config.ConnState = func(c net.Conn, s http.ConnState) {
		if s == http.StateNew {
			atomic.AddInt32(&conns, 1)
		}
	}
	srv.Start()
	defer srv.Close()

	r := New()
	for i := 0; i < 3; i++ {
		resp, err := r.Get(srv.URL, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if resp.String() != "ok" {
			t.Fatalf("body = %q", resp.String())
		}
	}
	if n := atomic.LoadInt32(&conns); n != 1 {
		t.Fatalf("expected 1 connection, got %d", n)
	}
}

func TestTimeoutStillApplies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	start := time.Now()
	if _, err := New().Get(srv.URL, Timeout(100*time.Millisecond)); err == nil {
		t.Fatal("expected timeout error")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("timeout not applied, took %v", d)
	}
}

func TestTimeoutDoesNotMutateCallerClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	}))
	defer srv.Close()
	client := &http.Client{Timeout: 7 * time.Second}
	r := New()
	baseTimeout := r.Client().Timeout
	if _, err := r.Get(srv.URL, client, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(srv.URL, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if client.Timeout != 7*time.Second {
		t.Fatalf("caller client timeout mutated: %v", client.Timeout)
	}
	if r.Client().Timeout != baseTimeout {
		t.Fatalf("req client timeout mutated: %v", r.Client().Timeout)
	}
}

type closeTracker struct {
	io.Reader
	closed int32
}

func (c *closeTracker) Close() error {
	atomic.StoreInt32(&c.closed, 1)
	return nil
}

func TestGzipBodyCloseClosesUnderlying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		io.WriteString(gz, "hi")
		gz.Close()
	}))
	defer srv.Close()

	resp, err := New().Get(srv.URL, Header{"Accept-Encoding": "gzip"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.String() != "hi" {
		t.Fatalf("body = %q", resp.String())
	}

	// Closing the decoded body must close the underlying network body.
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	io.WriteString(gz, "x")
	gz.Close()
	under := &closeTracker{Reader: &buf}
	body, err := newGzipBody(under)
	if err != nil {
		t.Fatal(err)
	}
	body.Close()
	if atomic.LoadInt32(&under.closed) != 1 {
		t.Fatal("underlying body not closed")
	}
}

func TestFileOpenErrorIsReturned(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := openFile
	openFile = func(string) (*os.File, error) { return nil, errors.New("open denied") }
	defer func() { openFile = orig }()

	v := File(path)
	err, ok := v.(error)
	if !ok {
		t.Fatalf("expected error, got %T", v)
	}
	if !strings.Contains(err.Error(), "open denied") {
		t.Fatalf("unexpected error: %v", err)
	}
	// Do must report it as a request-build error, not crash.
	if _, err := New().Post("http://127.0.0.1:1/", v); err == nil {
		t.Fatal("expected error from Post")
	}
}

func TestClientLazyInitIsSafe(t *testing.T) {
	for round := 0; round < 50; round++ {
		r := New()
		r.client = nil
		const n = 32
		var wg sync.WaitGroup
		start := make(chan struct{})
		got := make([]*http.Client, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				got[i] = r.Client()
			}(i)
		}
		close(start)
		wg.Wait()
		for i := 1; i < n; i++ {
			if got[i] != got[0] {
				t.Fatalf("round %d: Client() returned different clients", round)
			}
		}
	}
}
