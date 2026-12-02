package evo

import (
	"os"
	"testing"

	"github.com/getevo/evo/v2/lib/settings"
)

// TestSetupWithoutConfig runs Setup in an empty dir (no config.yml, no HTTP
// section) and checks the HTTP settings fall back to the struct defaults.
func TestSetupWithoutConfig(t *testing.T) {
	dir := t.TempDir() // created first so its cleanup runs after the chdir back
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	oldHTTP, oldFiber, oldApp, oldPath := http, fiberConfig, app, settings.ConfigPath
	t.Cleanup(func() {
		_ = os.Chdir(wd)
		http, fiberConfig, app, settings.ConfigPath = oldHTTP, oldFiber, oldApp, oldPath
		_ = settings.Reload()
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	settings.ConfigPath = "./config.yml"
	http = HTTPConfig{}

	if err := Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if http.Host != "0.0.0.0" || http.Port != "8080" {
		t.Fatalf("want 0.0.0.0:8080, got %q:%q", http.Host, http.Port)
	}
	// Defaults match fiber's own, so a short HTTP section behaves as before.
	if http.ServerHeader != "" || fiberConfig.ServerHeader != "" {
		t.Fatalf("ServerHeader: want none, got http=%q fiber=%q", http.ServerHeader, fiberConfig.ServerHeader)
	}
	if fiberConfig.BodyLimit != 4*1024*1024 || fiberConfig.ReadTimeout != 0 || fiberConfig.WriteTimeout != 0 ||
		fiberConfig.Concurrency != 256*1024 || fiberConfig.ReadBufferSize != 8192 || fiberConfig.WriteBufferSize != 8192 {
		t.Fatalf("size/duration defaults not applied: BodyLimit=%d ReadTimeout=%v", fiberConfig.BodyLimit, fiberConfig.ReadTimeout)
	}
	if app == nil {
		t.Fatal("app is nil")
	}
}
