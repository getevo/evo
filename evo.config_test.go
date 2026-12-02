package evo

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	dbpkg "github.com/getevo/evo/v2/lib/db"
	"github.com/getevo/evo/v2/lib/settings"
	"github.com/getevo/evo/v2/lib/sqlite"
	"github.com/gofiber/fiber/v3"
)

// setupWithConfig runs Setup in a temp dir holding yml as config.yml and
// restores the globals afterwards.
func setupWithConfig(t *testing.T, yml string) {
	t.Helper()
	dir := t.TempDir()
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
	if err := os.WriteFile("config.yml", []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	settings.ConfigPath = "./config.yml"
	http = HTTPConfig{}
	if err := Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
}

// TestSetupPartialHTTPSection checks keys left out of a short HTTP section
// get their defaults instead of staying empty.
func TestSetupPartialHTTPSection(t *testing.T) {
	setupWithConfig(t, "HTTP:\n  port: \"9090\"\n")
	if http.Port != "9090" {
		t.Fatalf("port from config lost: %q", http.Port)
	}
	if http.Host != "0.0.0.0" || http.ServerHeader != "" || !http.Recover {
		t.Fatalf("defaults missing: host=%q header=%q recover=%v", http.Host, http.ServerHeader, http.Recover)
	}
	// Missing keys keep fiber's own defaults, as before Register applied them.
	if fiberConfig.ReadTimeout != 0 || fiberConfig.BodyLimit != 4*1024*1024 {
		t.Fatalf("fiber defaults missing: ReadTimeout=%v BodyLimit=%d", fiberConfig.ReadTimeout, fiberConfig.BodyLimit)
	}
}

// TestListenConfig checks Prefork, Network and EnablePrintRoutes reach
// fiber.ListenConfig, and that the defaults keep fiber's behavior.
func TestListenConfig(t *testing.T) {
	old := http
	t.Cleanup(func() { http = old })

	http = HTTPConfig{Network: "tcp4"}
	lc := listenConfig()
	if lc.EnablePrefork || lc.EnablePrintRoutes || lc.ListenerNetwork != fiber.NetworkTCP4 || !lc.DisableStartupMessage {
		t.Fatalf("defaults: %+v", lc)
	}

	http = HTTPConfig{Prefork: true, Network: "tcp6", EnablePrintRoutes: true}
	lc = listenConfig()
	if !lc.EnablePrefork || !lc.EnablePrintRoutes || lc.ListenerNetwork != fiber.NetworkTCP6 {
		t.Fatalf("settings not passed: %+v", lc)
	}
}

// TestSetupETag checks HTTP.ETag adds an ETag header, and is off by default.
func TestSetupETag(t *testing.T) {
	for _, tc := range []struct {
		yml  string
		want bool
	}{
		{"HTTP:\n  etag: true\n", true},
		{"", false},
	} {
		t.Run(tc.yml, func(t *testing.T) {
			setupWithConfig(t, tc.yml)
			app.Get("/x", func(c fiber.Ctx) error { return c.SendString("hello") })
			resp, err := app.Test(httptest.NewRequest("GET", "/x", nil))
			if err != nil {
				t.Fatal(err)
			}
			if got := resp.Header.Get("ETag") != ""; got != tc.want {
				t.Fatalf("want ETag=%v, got header %q", tc.want, resp.Header.Get("ETag"))
			}
		})
	}
}

// TestSetupCompressedFileSuffix checks the gzip suffix comes from the config
// and the default matches fiber's own.
func TestSetupCompressedFileSuffix(t *testing.T) {
	setupWithConfig(t, "HTTP:\n  compressed_file_suffix: .my.gz\n")
	if got := fiberConfig.CompressedFileSuffixes["gzip"]; got != ".my.gz" {
		t.Fatalf("want .my.gz, got %q", got)
	}
	if fiberConfig.CompressedFileSuffixes["br"] == "" || fiberConfig.CompressedFileSuffixes["zstd"] == "" {
		t.Fatalf("br/zstd suffixes lost: %v", fiberConfig.CompressedFileSuffixes)
	}
}

func TestSetupCompressedFileSuffixDefault(t *testing.T) {
	setupWithConfig(t, "")
	if got := fiberConfig.CompressedFileSuffixes["gzip"]; got != ".fiber.gz" {
		t.Fatalf("want fiber default .fiber.gz, got %q", got)
	}
}

// TestDatabasePool checks the pool settings reach *sql.DB, and that an
// in-memory SQLite database keeps its single connection.
func TestDatabasePool(t *testing.T) {
	for _, tc := range []struct {
		name, server string
		want         int
	}{
		{"file", "FILE", 7},
		{"file without pool keys", "FILE-NOPOOL", 0}, // not applied: Go's default
		{"memory", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := tc.server
			pool := "  max-open-connections: 7\n  max-idle-connections: 3\n  connection-max-lifetime: 2h\n"
			if server == "FILE-NOPOOL" {
				server, pool = "FILE", ""
			}
			if server == "FILE" {
				server = filepath.ToSlash(filepath.Join(t.TempDir(), "pool.db"))
			}
			oldPath, oldDB, oldDriver := settings.ConfigPath, db, dbpkg.GetDriver()
			t.Cleanup(func() {
				if db != nil {
					if s, err := db.DB(); err == nil {
						_ = s.Close()
					}
				}
				settings.ConfigPath, db = oldPath, oldDB
				dbpkg.RegisterDriver(oldDriver)
				_ = settings.Reload()
			})
			settings.ConfigPath = filepath.Join(t.TempDir(), "config.yml")
			yml := "Database:\n  enabled: true\n  type: sqlite\n  server: \"" + server + "\"\n" + pool
			if err := os.WriteFile(settings.ConfigPath, []byte(yml), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := settings.Reload(); err != nil {
				t.Fatal(err)
			}
			dbpkg.RegisterDriver(sqlite.Driver{})
			db = nil
			if err := setupDatabase(); err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			if got := sqlDB.Stats().MaxOpenConnections; got != tc.want {
				t.Fatalf("MaxOpenConnections: want %d, got %d", tc.want, got)
			}
		})
	}
}

// TestDatabaseSQLiteNoServer checks a SQLite section without a server still
// opens an in-memory database (the Server default must not leak into it).
func TestDatabaseSQLiteNoServer(t *testing.T) {
	oldPath, oldDB, oldDriver := settings.ConfigPath, db, dbpkg.GetDriver()
	dir := t.TempDir()
	wd, _ := os.Getwd()
	t.Cleanup(func() {
		_ = os.Chdir(wd)
		settings.ConfigPath, db = oldPath, oldDB
		dbpkg.RegisterDriver(oldDriver)
		_ = settings.Reload()
	})
	_ = os.Chdir(dir)
	settings.ConfigPath = filepath.Join(dir, "config.yml")
	if err := os.WriteFile(settings.ConfigPath, []byte("Database:\n  enabled: true\n  type: sqlite\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := settings.Reload(); err != nil {
		t.Fatal(err)
	}
	dbpkg.RegisterDriver(sqlite.Driver{})
	db = nil
	if err := setupDatabase(); err != nil {
		t.Fatal(err)
	}
	if s, err := db.DB(); err == nil {
		defer s.Close()
		if got := s.Stats().MaxOpenConnections; got != 1 {
			t.Fatalf("want in-memory (1 conn), got MaxOpenConnections=%d", got)
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "config.yml" {
			t.Fatalf("unexpected file created: %s", e.Name())
		}
	}
}
