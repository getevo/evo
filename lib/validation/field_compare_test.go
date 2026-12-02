package validation

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/getevo/evo/v2/lib/generic"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type cmpModel struct {
	Min    int
	Max    uint
	Price  float64
	PMin   *int
	PMax   *int
	PNil   *int
	Name   string
	PName  *string
	PName2 *string
}

func cmpStmt(t *testing.T, m *cmpModel) *gorm.Statement {
	t.Helper()
	s, err := schema.Parse(m, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	return &gorm.Statement{Model: m, Schema: s}
}

func ip(i int) *int       { return &i }
func sp(s string) *string { return &s }

func TestCompareFieldsNumericKinds(t *testing.T) {
	m := &cmpModel{Min: 5, Max: 10, Price: 7.5, PMin: ip(3), PMax: ip(8)}
	stmt := cmpStmt(t, m)
	f := stmt.Schema.FieldsByName
	cases := []struct {
		fn      func([]string, *generic.Value, *gorm.Statement, *schema.Field) error
		field   string
		other   string
		wantErr bool
	}{
		{ltFieldValidator, "Min", "Max", false},    // int vs uint
		{gtFieldValidator, "Min", "Max", true},     // int vs uint
		{gtFieldValidator, "Max", "Min", false},    // uint vs int
		{lteFieldValidator, "Min", "Price", false}, // int vs float
		{gteFieldValidator, "Price", "Min", false},
		{gtFieldValidator, "Min", "PMin", false},  // int vs *int
		{ltFieldValidator, "PMin", "PMax", false}, // *int vs *int
		{gtFieldValidator, "PMin", "PMax", true},
		{gtFieldValidator, "Min", "PNil", false}, // nil pointer: nothing to compare
	}
	for _, c := range cases {
		v, _ := f[c.field].ValueOf(context.Background(), reflectValue(m))
		g := generic.Parse(v)
		err := c.fn([]string{"", c.other}, &g, stmt, f[c.field])
		if (err != nil) != c.wantErr {
			t.Errorf("%s vs %s: err=%v wantErr=%v", c.field, c.other, err, c.wantErr)
		}
	}
}

func TestSameDifferentDeref(t *testing.T) {
	m := &cmpModel{Name: "a", PName: sp("a"), PName2: sp("a")}
	stmt := cmpStmt(t, m)
	f := stmt.Schema.FieldsByName
	run := func(fn func([]string, *generic.Value, *gorm.Statement, *schema.Field) error, field, other string) error {
		v, _ := f[field].ValueOf(context.Background(), reflectValue(m))
		g := generic.Parse(v)
		return fn([]string{"", other}, &g, stmt, f[field])
	}
	if err := run(sameValidator, "PName", "PName2"); err != nil {
		t.Errorf("same on equal pointers: %v", err)
	}
	if err := run(sameValidator, "Name", "PName"); err != nil {
		t.Errorf("same string vs *string: %v", err)
	}
	if err := run(differentValidator, "PName", "PName2"); err == nil {
		t.Errorf("different on equal pointers: expected error")
	}
	*m.PName2 = "b"
	if err := run(sameValidator, "PName", "PName2"); err == nil {
		t.Errorf("same on different values: expected error")
	}
	if err := run(differentValidator, "PName", "PName2"); err != nil {
		t.Errorf("different on different values: %v", err)
	}
}

func reflectValue(m *cmpModel) reflect.Value { return reflect.ValueOf(m) }

type decimalLike struct{ s string }

func (d decimalLike) String() string { return d.s }

func TestCompareNumbersStringer(t *testing.T) {
	c, ok := compareNumbers(reflect.ValueOf(decimalLike{"7.5"}), reflect.ValueOf(5))
	if !ok || c != 1 {
		t.Errorf("decimal-like 7.5 vs 5: got %d, %v", c, ok)
	}
	if _, ok := compareNumbers(reflect.ValueOf(decimalLike{"abc"}), reflect.ValueOf(5)); ok {
		t.Errorf("non-numeric stringer should not compare")
	}
}
