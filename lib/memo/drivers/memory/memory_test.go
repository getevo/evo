package memory

import (
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/memo/kv"
)

func setup(t *testing.T) {
	t.Helper()
	if err := Driver.Flush(); err != nil {
		t.Fatal(err)
	}
	Driver.SetPrefix("")
}

// Bug 1: the driver must work without an explicit SetSerializer call.
func TestDefaultSerializer(t *testing.T) {
	setup(t)
	if err := Driver.Set("k", map[string]int{"a": 1}, time.Minute); err != nil {
		t.Fatal(err)
	}
	var out map[string]int
	if !Driver.Get("k", &out) || out["a"] != 1 {
		t.Fatalf("got %v", out)
	}
}

// Bug 2: GetRaw must report a hit, so Replace works.
func TestGetRawAndReplace(t *testing.T) {
	setup(t)
	_ = Driver.SetRaw("raw", []byte("x"), time.Minute)
	b, ok := Driver.GetRaw("raw")
	if !ok || string(b) != "x" {
		t.Fatalf("GetRaw = %q, %v", b, ok)
	}
	if Driver.Replace("missing", 1) {
		t.Fatal("Replace on missing key must fail")
	}
	_ = Driver.Set("r", 1, time.Hour)
	if !Driver.Replace("r", 2) {
		t.Fatal("Replace on existing key must succeed")
	}
	var v int
	exp, ok := Driver.GetWithExpiration("r", &v)
	if !ok || v != 2 {
		t.Fatalf("got %v %v", v, ok)
	}
	if exp.IsZero() || time.Until(exp) < 59*time.Minute {
		t.Fatalf("Replace without duration should keep TTL, got %v", exp)
	}
	// with bucket
	_ = Driver.Set("rb", 1, kv.Bucket("b"))
	if !Driver.Replace("rb", 3, kv.Bucket("b")) {
		t.Fatal("Replace with bucket must succeed")
	}
	Driver.Get("rb", &v, kv.Bucket("b"))
	if v != 3 {
		t.Fatalf("got %v", v)
	}
}

// Bug 3: keys with no duration must never expire.
func TestNoExpiry(t *testing.T) {
	setup(t)
	_ = Driver.Set("p1", "v")
	_ = Driver.Set("p2", "v", time.Duration(-1))
	_ = Driver.SetRaw("p3", []byte("v"))
	_ = Driver.Set("short", "v", time.Second)
	time.Sleep(2100 * time.Millisecond)
	var s string
	if !Driver.Get("p1", &s) || !Driver.Get("p2", &s) {
		t.Fatal("permanent key expired")
	}
	if _, ok := Driver.GetRaw("p3"); !ok {
		t.Fatal("permanent raw key expired")
	}
	if Driver.Get("short", &s) {
		t.Fatal("short key should have expired")
	}
	exp, ok := Driver.GetWithExpiration("p1", &s)
	if !ok || !exp.IsZero() {
		t.Fatalf("permanent key expiration = %v, %v; want zero time", exp, ok)
	}
}

// Bug 4: Increment/Decrement on a new key.
func TestIncrementDecrement(t *testing.T) {
	setup(t)
	v, err := Driver.Increment("c", 5)
	if err != nil || v != 5 {
		t.Fatalf("Increment new = %v, %v", v, err)
	}
	v, err = Driver.Increment("c", 2)
	if err != nil || v != 7 {
		t.Fatalf("Increment existing = %v, %v", v, err)
	}
	var got int64
	if !Driver.Get("c", &got) || got != 7 {
		t.Fatalf("stored = %v", got)
	}
	v, err = Driver.Decrement("d", 3)
	if err != nil || v != -3 {
		t.Fatalf("Decrement new = %v, %v", v, err)
	}
	v, _ = Driver.Decrement("c", 4)
	if v != 3 {
		t.Fatalf("Decrement existing = %v", v)
	}
	// existing TTL is kept
	_ = Driver.Set("t", 1, time.Hour)
	_, _ = Driver.Increment("t", 1)
	exp, ok := Driver.GetWithExpiration("t", &got)
	if !ok || got != 2 || exp.IsZero() {
		t.Fatalf("TTL lost: %v %v %v", got, exp, ok)
	}
}

// Bug 5: ItemCount and SetPrefix.
func TestItemCountAndPrefix(t *testing.T) {
	setup(t)
	_ = Driver.Set("a", 1)
	_ = Driver.Set("b", 1)
	if n := Driver.ItemCount(); n != 2 {
		t.Fatalf("ItemCount = %d", n)
	}
	Driver.SetPrefix("app1:")
	_ = Driver.Set("a", 10)
	Driver.SetPrefix("app2:")
	var v int
	if Driver.Get("a", &v) {
		t.Fatal("prefix not applied")
	}
	Driver.SetPrefix("app1:")
	if !Driver.Get("a", &v) || v != 10 {
		t.Fatalf("got %v", v)
	}
	Driver.SetPrefix("")
	Driver.Get("a", &v)
	if v != 1 {
		t.Fatalf("got %v", v)
	}
}

// Bug 7: empty janitor setting uses the default silently.
func TestJanitorInterval(t *testing.T) {
	if d := janitorInterval(""); d != defaultJanitorInterval {
		t.Fatalf("empty = %v", d)
	}
	if d := janitorInterval("bad"); d != defaultJanitorInterval {
		t.Fatalf("bad = %v", d)
	}
	if d := janitorInterval("5s"); d != 5*time.Second {
		t.Fatalf("5s = %v", d)
	}
}
