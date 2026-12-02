package redis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/memo"
	"github.com/getevo/evo/v2/lib/settings"
	"github.com/go-redis/redis/v8"
)

var errStop = errors.New("stop: captured")

// captureHook records each command's args and stops it before it hits the network.
type captureHook struct{ cmds []string }

func (h *captureHook) BeforeProcess(ctx context.Context, cmd redis.Cmder) (context.Context, error) {
	var parts []string
	for _, a := range cmd.Args() {
		if b, ok := a.([]byte); ok {
			a = string(b)
		}
		parts = append(parts, strings.ToLower(fmt.Sprint(a)))
	}
	h.cmds = append(h.cmds, strings.Join(parts, " "))
	return ctx, errStop
}
func (h *captureHook) AfterProcess(context.Context, redis.Cmder) error { return nil }
func (h *captureHook) BeforeProcessPipeline(ctx context.Context, _ []redis.Cmder) (context.Context, error) {
	return ctx, errStop
}
func (h *captureHook) AfterProcessPipeline(context.Context, []redis.Cmder) error { return nil }

func withCapture(t *testing.T) *captureHook {
	t.Helper()
	old, oldPrefix := Client, prefix
	c := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	h := &captureHook{}
	c.AddHook(h)
	Client, prefix = c, ""
	t.Cleanup(func() { _ = c.Close(); Client, prefix = old, oldPrefix })
	return h
}

func TestSetWithoutDurationIsPermanent(t *testing.T) {
	cases := []struct {
		name string
		call func()
		want string
	}{
		{"Set default", func() { _ = Driver.Set("k", "v") }, `set k "v"`},
		{"Set PERMANENT", func() { _ = Driver.Set("k", "v", memo.PERMANENT) }, `set k "v"`},
		{"SetRaw default", func() { _ = Driver.SetRaw("k", []byte("v")) }, `set k v`},
		{"SetNX default", func() { _, _ = Driver.SetNX("k", "v") }, `setnx k "v"`},
		{"Set 10s", func() { _ = Driver.Set("k", "v", 10*time.Second) }, `set k "v" ex 10`},
		{"Replace default keeps TTL", func() { Driver.Replace("k", "v") }, `set k "v" keepttl xx`},
		{"Replace 10s", func() { Driver.Replace("k", "v", 10*time.Second) }, `set k "v" ex 10 xx`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := withCapture(t)
			c.call()
			if len(h.cmds) != 1 || h.cmds[0] != c.want {
				t.Errorf("sent %q, want [%q]", h.cmds, c.want)
			}
		})
	}
}

// TestKeepTTLIntegration runs against a real server; set EVO_TEST_REDIS_ADDR.
func TestKeepTTLIntegration(t *testing.T) {
	addr := os.Getenv("EVO_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("EVO_TEST_REDIS_ADDR not set")
	}
	settings.Set("CACHE.REDIS_ADDRESS", addr)
	settings.Set("CACHE.REDIS_PREFIX", "evotest:")
	if err := Driver.Register(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := "keepttl"
	defer Client.Del(ctx, prefix+key)

	// Set without a duration must make the key permanent, not keep an old TTL.
	if err := Client.Set(ctx, prefix+key, `"old"`, 100*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if err := Driver.Set(key, "new"); err != nil {
		t.Fatal(err)
	}
	if ttl := Client.TTL(ctx, prefix+key).Val(); ttl != -1 {
		t.Errorf("after Set without duration TTL = %v, want -1 (no expiry)", ttl)
	}

	// Replace without a duration keeps the current TTL.
	if err := Driver.Set(key, "a", 100*time.Second); err != nil {
		t.Fatal(err)
	}
	if !Driver.Replace(key, "b") {
		t.Fatal("Replace on existing key returned false")
	}
	if ttl := Client.TTL(ctx, prefix+key).Val(); ttl <= 0 {
		t.Errorf("after Replace TTL = %v, want kept (>0)", ttl)
	}
	var got string
	if !Driver.Get(key, &got) || got != "b" {
		t.Errorf("Get after Replace = %q", got)
	}

	// Replace on a missing key must not create it.
	if Driver.Replace("missing-key", "x") {
		t.Error("Replace on missing key returned true")
	}
	if Driver.Exists("missing-key") {
		t.Error("Replace created a missing key")
	}
}
