package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type regTestConfig struct {
	Host    string        `default:"0.0.0.0" yaml:"host" json:"host"`
	Port    string        `default:"8080" yaml:"port" json:"port"`
	MaxOpen int           `default:"100" yaml:"max-open-connections" json:"max-open-connections"`
	Timeout time.Duration `default:"1s" yaml:"read_timeout" json:"read_timeout"`
	Recover bool          `default:"true" yaml:"recover" json:"recover"`
	NoTag   string
}

// useConfig points ConfigPath at a temp file with yml (or no file when yml
// is empty) and resets the registry, data and callbacks.
func useConfig(t *testing.T, yml string) {
	t.Helper()
	resetCallbacks(t)
	resetRegistry(t)
	old := ConfigPath
	ConfigPath = filepath.Join(t.TempDir(), "config.yml")
	if yml != "" {
		if err := os.WriteFile(ConfigPath, []byte(yml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ConfigPath = old
		resetRegistry(t)
		_ = Reload()
	})
	if err := Reload(); err != nil {
		t.Fatal(err)
	}
}

// TestRegisterSettingDefaults checks Setting.Value is used as a default and a
// loaded value always wins.
func TestRegisterSettingDefaults(t *testing.T) {
	useConfig(t, "NATSX:\n  SERVER: nats://cfg:4222\n")
	_ = Register(
		SettingDomain{Domain: "NATSX", Title: "x"},
		Setting{Domain: "NATSX", Name: "SERVER", Value: "nats://default:4222"},
		&Setting{Domain: "NATSX", Name: "RANDOMIZE", Value: "true"},
		Setting{Domain: "NATSX", Name: "EMPTY"},
	)
	if got := Get("NATSX.SERVER").String(); got != "nats://cfg:4222" {
		t.Errorf("config value must win, got %q", got)
	}
	if !Get("NATSX.RANDOMIZE").Bool() {
		t.Errorf("default not applied: %q", Get("NATSX.RANDOMIZE").String())
	}
	if ok, _ := Has("NATSX.EMPTY"); ok {
		t.Error("a setting without Value must not create a key")
	}
	// Defaults survive a reload.
	if err := Reload(); err != nil {
		t.Fatal(err)
	}
	if !Get("NATSX.RANDOMIZE").Bool() || Get("NATSX.SERVER").String() != "nats://cfg:4222" {
		t.Errorf("after Reload: RANDOMIZE=%q SERVER=%q", Get("NATSX.RANDOMIZE").String(), Get("NATSX.SERVER").String())
	}
}

// TestRegisterBeforeInit checks a default registered before Init is applied.
func TestRegisterBeforeInit(t *testing.T) {
	resetCallbacks(t)
	resetRegistry(t)
	t.Cleanup(func() { resetRegistry(t); _ = Reload() })
	_ = Register(Setting{Domain: "EARLY", Name: "KEY", Value: "v"})
	if err := Reload(); err != nil {
		t.Fatal(err)
	}
	if got := Get("EARLY.KEY").String(); got != "v" {
		t.Fatalf("want v, got %q", got)
	}
}

// TestRegisterStruct checks the struct form: no section, partial section and
// env-only values all end up in Get(domain).Cast.
func TestRegisterStruct(t *testing.T) {
	cast := func(t *testing.T) regTestConfig {
		var c regTestConfig
		_ = Register("REGX", &c)
		if err := Get("REGX").Cast(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}

	t.Run("no section", func(t *testing.T) {
		useConfig(t, "")
		c := cast(t)
		if c.Host != "0.0.0.0" || c.Port != "8080" || c.MaxOpen != 100 || c.Timeout != time.Second || !c.Recover {
			t.Fatalf("defaults not applied: %+v", c)
		}
		if got := Get("REGX.MAX_OPEN_CONNECTIONS").Int(); got != 100 {
			t.Fatalf("flat key: want 100, got %d", got)
		}
	})

	t.Run("partial section", func(t *testing.T) {
		useConfig(t, "REGX:\n  port: \"9090\"\n  recover: false\n  max-open-connections: 7\n")
		c := cast(t)
		if c.Port != "9090" || c.Recover || c.MaxOpen != 7 {
			t.Fatalf("config values lost: %+v", c)
		}
		if c.Host != "0.0.0.0" || c.Timeout != time.Second {
			t.Fatalf("missing keys must get defaults: %+v", c)
		}
	})

	t.Run("unknown key", func(t *testing.T) {
		// A key that matches no field used to make Cast stop half way.
		useConfig(t, "REGX:\n  typo_key: 1\n  port: \"9393\"\n")
		c := cast(t)
		if c.Port != "9393" || c.Host != "0.0.0.0" || c.MaxOpen != 100 || !c.Recover {
			t.Fatalf("got %+v", c)
		}
		if Get("REGX.TYPO_KEY").Int() != 1 {
			t.Fatal("flat key for the unknown entry must stay")
		}
	})

	t.Run("field name keys", func(t *testing.T) {
		useConfig(t, "REGX:\n  Port: \"9191\"\n  MaxOpen: 3\n")
		c := cast(t)
		if c.Port != "9191" || c.MaxOpen != 3 || c.Host != "0.0.0.0" {
			t.Fatalf("got %+v", c)
		}
	})

	t.Run("env only", func(t *testing.T) {
		t.Setenv("REGX_PORT", "7070")
		useConfig(t, "")
		c := cast(t)
		if c.Port != "7070" || c.Host != "0.0.0.0" {
			t.Fatalf("env value lost: %+v", c)
		}
	})

	t.Run("register before init", func(t *testing.T) {
		useConfig(t, "REGX:\n  port: \"9292\"\n")
		var c regTestConfig
		_ = Register("REGX", &c)
		if err := Reload(); err != nil {
			t.Fatal(err)
		}
		_ = Get("REGX").Cast(&c)
		if c.Port != "9292" || c.Host != "0.0.0.0" {
			t.Fatalf("got %+v", c)
		}
	})
}
