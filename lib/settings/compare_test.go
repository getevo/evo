package settings

import "testing"

type sliceHolder struct{ Items []string }

// ifaceHolder has a comparable type, but != panics when V holds a slice.
type ifaceHolder struct{ V any }

// TestSetUncomparableValues checks Set/SetMulti do not panic on slices, maps
// and structs holding them, and fire callbacks only on a real change.
func TestSetUncomparableValues(t *testing.T) {
	resetCallbacks(t)
	mu.Lock()
	data = map[string]any{}
	mu.Unlock()

	calls := 0
	Track("UNCMP.*", func() { calls++ })
	calls = 0 // Track calls the callback once on register

	Set("UNCMP.SLICE", []string{"a"})
	Set("UNCMP.SLICE", []string{"a"}) // equal: no callback
	Set("UNCMP.SLICE", []string{"b"}) // changed
	Set("UNCMP.MAP", map[string]any{"k": 1})
	Set("UNCMP.MAP", map[string]any{"k": 1}) // equal: no callback
	Set("UNCMP.STRUCT", sliceHolder{Items: []string{"a"}})
	Set("UNCMP.STRUCT", sliceHolder{Items: []string{"a"}}) // equal: no callback
	Set("UNCMP.STRUCT", 5)                                 // type changed
	Set("UNCMP.NIL", nil)
	Set("UNCMP.NIL", nil) // equal: no callback
	Set("UNCMP.NIL", []int{1})
	Set("UNCMP.IFACE", ifaceHolder{V: []int{1}})
	Set("UNCMP.IFACE", ifaceHolder{V: []int{1}}) // equal: no callback
	if calls != 8 {
		t.Fatalf("Set: want 8 callbacks, got %d", calls)
	}

	calls = 0
	SetMulti(map[string]any{
		"UNCMP.SLICE":  []string{"b"},          // equal
		"UNCMP.MAP":    map[string]any{"k": 2}, // changed
		"UNCMP.STRUCT": 5,                      // equal
		"UNCMP.NIL":    []int{1},               // equal
	})
	if calls != 1 {
		t.Fatalf("SetMulti: want 1 callback, got %d", calls)
	}
}
