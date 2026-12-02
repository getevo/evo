package generic

import (
	"reflect"
	"sync"
	"testing"
)

func TestNilSafe(t *testing.T) {
	nilV := Parse(nil)
	if nilV.Is("int") {
		t.Error("Is on nil")
	}
	if nilV.IsAny(reflect.Int, "int", 1) {
		t.Error("IsAny on nil")
	}
	if Parse(1).IsAny(nil) {
		t.Error("IsAny(nil item)")
	}
	if nilV.HasProp("x") {
		t.Error("HasProp on nil")
	}
	if Parse(5).HasProp("x") {
		t.Error("HasProp on int")
	}
	if nilV.New().Input != nil {
		t.Error("New on nil")
	}
	if nilV.FieldNames() != nil || nilV.Props() != nil || nilV.GetName("x") != "" {
		t.Error("FieldNames/Props/GetName on nil")
	}
	if TypeOf(nil).Is("int") || TypeOf(1).Is(nil) {
		t.Error("Type.Is with nil")
	}
	if TypeOf(nil).Indirect() == nil {
		t.Error("Type.Indirect on nil")
	}
	if !Parse(nil).Prop("x").IsNil() {
		t.Error("Prop on nil")
	}
}

func TestPropMissing(t *testing.T) {
	type S struct{ A int }
	if !Parse(S{}).Prop("Missing").IsNil() {
		t.Error("missing struct field")
	}
	if !Parse(map[string]int{}).Prop("missing").IsNil() {
		t.Error("missing map key")
	}
}

func TestFieldNamesNoPanic(t *testing.T) {
	type Inner struct{ B int }
	type S struct {
		A  int
		In Inner
		mu sync.Mutex
	}
	var nilPtr *S
	got1 := Parse(&S{}).FieldNames()
	got2 := Parse(nilPtr).FieldNames()
	if !reflect.DeepEqual(got1, got2) || len(got1) == 0 || got1[0] != "A" || got1[1] != "B" {
		t.Errorf("FieldNames = %v / %v", got1, got2)
	}
	if len(Parse(nilPtr).Props()) != len(Parse(&S{}).Props()) {
		t.Error("Props on nil pointer")
	}
}
