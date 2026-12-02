package try

import (
	"testing"

	"github.com/getevo/evo/v2/lib/panics"
)

func TestFinallyRunsAfterPanic(t *testing.T) {
	var order []string
	This(func() {
		panic("boom")
	}).Finally(func() {
		order = append(order, "finally")
	}).Catch(func(err *panics.Recovered) {
		order = append(order, "catch")
	})
	if len(order) != 2 || order[0] != "catch" || order[1] != "finally" {
		t.Fatalf("order = %v, want [catch finally]", order)
	}
}

func TestFinallyRunsWithoutPanic(t *testing.T) {
	ran, caught := false, false
	This(func() {}).Finally(func() { ran = true }).Catch(func(*panics.Recovered) { caught = true })
	if !ran || caught {
		t.Fatalf("finally=%v catch=%v, want true,false", ran, caught)
	}
}

func TestFinallyRunsWhenCatchPanics(t *testing.T) {
	ran := false
	func() {
		defer func() { _ = recover() }()
		This(func() { panic("a") }).Finally(func() { ran = true }).Catch(func(*panics.Recovered) { panic("b") })
	}()
	if !ran {
		t.Fatal("finally did not run when catch panicked")
	}
}
