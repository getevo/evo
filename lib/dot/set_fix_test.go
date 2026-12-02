package dot_test

import (
	"testing"

	"github.com/getevo/evo/v2/lib/dot"
	"github.com/stretchr/testify/assert"
)

func TestSetIntKeyMap(t *testing.T) {
	m := map[int]any{1: map[string]any{}}
	assert.NoError(t, dot.Set(m, "1.name", "x"))
	assert.Equal(t, "x", m[1].(map[string]any)["name"])

	leaf := map[int]string{}
	assert.NoError(t, dot.Set(leaf, "7", "v"))
	assert.Equal(t, "v", leaf[7])

	assert.Error(t, dot.Set(leaf, "abc", "v"))
}

func TestSetTypedMapMissingIntermediate(t *testing.T) {
	m := map[string]map[string]int{}
	assert.NoError(t, dot.Set(m, "a.b", 3))
	assert.Equal(t, 3, m["a"]["b"])

	bad := map[string]int{}
	assert.Error(t, dot.Set(bad, "a.b", 3))
}

func TestSetNilMapField(t *testing.T) {
	type S struct{ Attrs map[string]any }
	var s S
	assert.NoError(t, dot.Set(&s, "Attrs.k", "v"))
	assert.Equal(t, "v", s.Attrs["k"])
}

func TestSetWrongValueTypeInMap(t *testing.T) {
	m := map[string]int{}
	assert.Error(t, dot.Set(m, "a", "not an int"))
}

func TestSetNilInput(t *testing.T) {
	assert.Error(t, dot.Set(nil, "a.b", 1))
	assert.Error(t, dot.Set(map[string]any{"a": nil}, "a.b", 1))
}
