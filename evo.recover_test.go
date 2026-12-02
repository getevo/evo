package evo

import (
	"net/http/httptest"
	"os"
	"testing"

	"github.com/getevo/evo/v2/lib/settings"
	"github.com/gofiber/fiber/v3"
)

// TestRecoverPanic checks a panicking handler returns 500 and the app keeps
// serving the next request.
func TestRecoverPanic(t *testing.T) {
	a := newTestApp()
	a.Use(recoverMiddleware())
	a.Get("/panic", func(c fiber.Ctx) error { panic("boom") })
	a.Get("/ok", func(c fiber.Ctx) error { return c.SendString("ok") })

	resp, err := a.Test(httptest.NewRequest("GET", "/panic", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}
	resp, err = a.Test(httptest.NewRequest("GET", "/ok", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("want 200 after panic, got %d", resp.StatusCode)
	}
}

// TestSetupRecoverDefault checks recovery is on when the HTTP section exists
// but has no recover key, and off when it is set to false.
func TestSetupRecoverDefault(t *testing.T) {
	for _, tc := range []struct {
		yml  string
		want bool
	}{
		{"HTTP:\n  port: \"9090\"\n", true},
		{"HTTP:\n  port: \"9090\"\n  recover: false\n", false},
		{"", true}, // no HTTP section: struct defaults
	} {
		dir := t.TempDir()
		wd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		oldHTTP, oldFiber, oldApp, oldPath := http, fiberConfig, app, settings.ConfigPath
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("config.yml", []byte(tc.yml), 0o644); err != nil {
			t.Fatal(err)
		}
		settings.ConfigPath = "./config.yml"
		http = HTTPConfig{}

		err = Setup()
		got, port := http.Recover, http.Port

		_ = os.Chdir(wd)
		http, fiberConfig, app, settings.ConfigPath = oldHTTP, oldFiber, oldApp, oldPath
		_ = settings.Reload()

		if err != nil {
			t.Fatalf("Setup: %v", err)
		}
		if tc.yml != "" && port != "9090" {
			t.Fatalf("config not loaded: port=%q", port)
		}
		if got != tc.want {
			t.Errorf("yml %q: want Recover=%v, got %v", tc.yml, tc.want, got)
		}
	}
}
