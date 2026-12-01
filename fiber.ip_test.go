package evo

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

// setProxyHeader sets HTTP.ProxyHeader for one test and clears the header cache.
func setProxyHeader(t *testing.T, h string) {
	t.Helper()
	old := fiberConfig.ProxyHeader
	fiberConfig.ProxyHeader = h
	ipHeaderCache.Store(nil)
	t.Cleanup(func() {
		fiberConfig.ProxyHeader = old
		ipHeaderCache.Store(nil)
	})
}

// ipRequest runs one request with the given headers and returns Request.IP().
func ipRequest(t *testing.T, headers map[string]string) string {
	t.Helper()
	a := newTestApp()
	a.Get("/ip", func(ctx fiber.Ctx) error {
		return ctx.SendString(Upgrade(ctx).IP())
	})
	req := httptest.NewRequest("GET", "/ip", nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := a.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func cachedHeader() string {
	if h := ipHeaderCache.Load(); h != nil {
		return *h
	}
	return ""
}

func TestRequestIP(t *testing.T) {
	// app.Test connects from 0.0.0.0.
	const remote = "0.0.0.0"

	tests := []struct {
		name        string
		proxyHeader string
		headers     map[string]string
		want        string
	}{
		{"no headers uses remote address", "", nil, remote},
		{"X-Real-IP", "", map[string]string{"X-Real-IP": "1.1.1.1"}, "1.1.1.1"},
		{"first entry of X-Forwarded-For", "", map[string]string{"X-Forwarded-For": " 2.2.2.2 , 10.0.0.1"}, "2.2.2.2"},
		{"order: CF-Connecting-IP wins", "", map[string]string{"X-Forwarded-For": "2.2.2.2", "CF-Connecting-IP": "3.3.3.3"}, "3.3.3.3"},
		{"empty header is skipped", "", map[string]string{"CF-Connecting-IP": " ", "X-Real-IP": "4.4.4.4"}, "4.4.4.4"},
		{"invalid header is skipped", "", map[string]string{"True-Client-IP": "nope", "X-Client-IP": "5.5.5.5"}, "5.5.5.5"},
		{"port is dropped", "", map[string]string{"X-Real-IP": "6.6.6.6:8080"}, "6.6.6.6"},
		{"IPv6", "", map[string]string{"X-Real-IP": "[2001:db8::1]:443"}, "2001:db8::1"},
		{"configured header first", "X-My-IP", map[string]string{"X-My-IP": "7.7.7.7", "CF-Connecting-IP": "8.8.8.8"}, "7.7.7.7"},
		{"configured header empty: other headers", "X-My-IP", map[string]string{"X-Real-IP": "8.8.8.8"}, "8.8.8.8"},
		{"configured header empty, no headers: remote", "X-My-IP", nil, remote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setProxyHeader(t, tt.proxyHeader)
			if got := ipRequest(t, tt.headers); got != tt.want {
				t.Errorf("IP() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRequestIPHeaderCache(t *testing.T) {
	setProxyHeader(t, "")

	// No header found: nothing is cached.
	ipRequest(t, nil)
	if got := cachedHeader(); got != "" {
		t.Fatalf("cached %q with no headers", got)
	}

	// First request finds X-Real-IP and caches it.
	if got := ipRequest(t, map[string]string{"X-Real-IP": "1.1.1.1"}); got != "1.1.1.1" {
		t.Fatalf("got %q", got)
	}
	if got := cachedHeader(); got != "X-Real-IP" {
		t.Fatalf("cached %q, want X-Real-IP", got)
	}

	// Later requests use the cached header, even if a higher-priority one is present.
	if got := ipRequest(t, map[string]string{"CF-Connecting-IP": "2.2.2.2", "X-Real-IP": "3.3.3.3"}); got != "3.3.3.3" {
		t.Fatalf("cached header not used: got %q", got)
	}

	// Cached header missing: search again and cache the new one.
	if got := ipRequest(t, map[string]string{"X-Forwarded-For": "4.4.4.4"}); got != "4.4.4.4" {
		t.Fatalf("search after miss failed: got %q", got)
	}
	if got := cachedHeader(); got != "X-Forwarded-For" {
		t.Fatalf("cached %q, want X-Forwarded-For", got)
	}
}

func TestRequestIPConfiguredHeaderCached(t *testing.T) {
	setProxyHeader(t, "X-My-IP")

	if got := ipRequest(t, map[string]string{"X-My-IP": "9.9.9.9"}); got != "9.9.9.9" {
		t.Fatalf("got %q", got)
	}
	if got := cachedHeader(); got != "X-My-IP" {
		t.Fatalf("cached %q, want X-My-IP", got)
	}
}
