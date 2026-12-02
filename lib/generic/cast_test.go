package generic

import (
	"math"
	"testing"
)

func TestFloatToIntCasts(t *testing.T) {
	f := 1e6
	if got := Parse(f).Int8(); got != 127 { // clamped like ParseInt("1000000", 10, 8)
		t.Errorf("Int8(1e6) = %d", got)
	}
	if got := Parse(-1.5).Uint8(); got != 0 {
		t.Errorf("Uint8(-1.5) = %d", got)
	}
	if got := Parse(f).Int32(); got != 1000000 {
		t.Errorf("Int32(1e6) = %d", got)
	}
	if got := Parse(1234.9).Int16(); got != 1234 {
		t.Errorf("Int16(1e6) = %d", got)
	}
	if got := Parse(float32(70000)).Uint32(); got != 70000 {
		t.Errorf("Uint32(float32 70000) = %d", got)
	}
	if got := Parse(1e7).Uint(); got != 10000000 {
		t.Errorf("Uint(1e7) = %d", got)
	}
	if got := Parse(&f).Int(); got != 1000000 {
		t.Errorf("Int(*float64 1e6) = %d", got)
	}
	if got := Parse(&f).Int64(); got != 1000000 {
		t.Errorf("Int64(*float64 1e6) = %d", got)
	}
	if got := Parse(&f).Uint64(); got != 1000000 {
		t.Errorf("Uint64(*float64 1e6) = %d", got)
	}
	var i int32
	if err := Parse(2.5e6).Cast(&i); err != nil || i != 2500000 {
		t.Errorf("Cast float->int32 = %d, %v", i, err)
	}
}

func TestUintBitSize(t *testing.T) {
	if got := Parse("5000000000").Uint(); got != 5000000000 {
		t.Errorf("Uint(5e9) = %d", got)
	}
	if got := Parse(uint64(math.MaxUint32) + 1).Uint(); got != math.MaxUint32+1 {
		t.Errorf("Uint(MaxUint32+1) = %d", got)
	}
}

func TestLeadingZeros(t *testing.T) {
	if got := Parse("08").Int64(); got != 8 {
		t.Errorf(`Int64("08") = %d`, got)
	}
	if got := Parse("010").Int64(); got != 10 {
		t.Errorf(`Int64("010") = %d`, got)
	}
	if got := Parse("09").Uint64(); got != 9 {
		t.Errorf(`Uint64("09") = %d`, got)
	}
	// hex still accepted
	if got := Parse("0x1f").Int64(); got != 31 {
		t.Errorf(`Int64("0x1f") = %d`, got)
	}
	if got := Parse("0x1f").Uint64(); got != 31 {
		t.Errorf(`Uint64("0x1f") = %d`, got)
	}
	var d int64
	if err := Parse("08").Cast(&d); err != nil || d != 8 {
		t.Errorf(`Cast("08") = %d, %v`, d, err)
	}
}

func TestNilPointerNoPanic(t *testing.T) {
	var p *int
	if got := ToString(p); got != "" {
		t.Errorf("ToString(nil ptr) = %q", got)
	}
	if v, err := Parse(p).Value(); err != nil || v != "" {
		t.Errorf("Value(nil ptr) = %v, %v", v, err)
	}
	if got := Parse(p).Int(); got != 0 {
		t.Errorf("Int(nil ptr) = %d", got)
	}
	type S struct{ A int }
	var s S
	_ = Parse(nil).Cast(&s)
	_ = Parse(p).Cast(&s)
}

func TestPointerSizeCast(t *testing.T) {
	n := 5
	var dst int
	if err := Parse(&n).Cast(&dst); err != nil || dst != 5 {
		t.Errorf("Cast(*int 5) = %d, %v", dst, err)
	}
}

func TestCastToMap(t *testing.T) {
	src := map[string]any{"a": 1, "b": 2}
	dst := map[string]int{}
	if err := Parse(src).Cast(&dst); err != nil {
		t.Errorf("Cast map->map err = %v", err)
	}
	if dst["a"] != 1 || dst["b"] != 2 {
		t.Errorf("Cast map->map = %v", dst)
	}
}
