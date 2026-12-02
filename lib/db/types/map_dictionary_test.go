package types

import (
	"testing"
	"time"
)

func TestDictionaryScanNil(t *testing.T) {
	var d Dictionary[string, int]
	d.Add("a", 1)
	if err := d.Scan(nil); err != nil {
		t.Fatal(err)
	}
	if i, _ := d.FindByKey("a"); i != -1 {
		t.Fatalf("expected empty dictionary after Scan(nil)")
	}
	d.Add("b", 2) // mutex must still be usable
}

func TestDictionaryNilJSON(t *testing.T) {
	var d *Dictionary[string, int]
	b, err := d.JSON()
	if err != nil || string(b) != "null" {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestMapZeroValueReads(t *testing.T) {
	var m Map[string, int]
	if v, ok := m.Get("x"); ok || v != 0 {
		t.Fatalf("Get on zero Map: %v %v", v, ok)
	}
	if m.Exists("x") {
		t.Fatal("Exists on zero Map")
	}
	m.Remove("x")
	if !m.RemoveCb("x", func(k string, v int, exists bool) bool { return !exists }) {
		t.Fatal("RemoveCb should return callback result")
	}
	m.Range(func(string, int) { t.Fatal("Range on zero Map yielded") })
	for range m.Iterate() {
		t.Fatal("Iterate on zero Map yielded")
	}
	if m.GetShard("x") != nil {
		t.Fatal("GetShard on zero Map should be nil")
	}
	if v, err := m.Value(); err != nil || v != "{}" {
		t.Fatalf("Value on zero Map: %v %v", v, err)
	}
}

func TestMapScanNullThenSet(t *testing.T) {
	for _, src := range []any{nil, "null", []byte("null")} {
		var m Map[string, int]
		if err := m.Scan(src); err != nil {
			t.Fatal(err)
		}
		m.Set("a", 1)
		if v, ok := m.Get("a"); !ok || v != 1 {
			t.Fatalf("src %v: Get after Set: %v %v", src, v, ok)
		}
	}
}

func TestMapWriteUninitializedPanicsClearly(t *testing.T) {
	defer func() {
		r := recover()
		if s, ok := r.(string); !ok || s == "" {
			t.Fatalf("expected descriptive panic, got %#v", r)
		}
	}()
	var m Map[string, int]
	m.Set("a", 1)
}

func TestMapIterateEarlyBreakDoesNotBlockWriters(t *testing.T) {
	m := NewMap[int]()
	keys := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for _, k := range keys {
		m.Set(k, 1)
	}
	for range m.Iterate() {
		break
	}
	done := make(chan struct{})
	go func() {
		for _, k := range keys { // one of these shards is held by the abandoned iteration
			m.Set(k, 2)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Set blocked: Iterate still holds shard lock after consumer stopped")
	}
}
