package async_test

import (
	"context"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/async"
)

// runWithin fails the test if fn does not return within d (used to catch hangs).
func runWithin(t *testing.T, d time.Duration, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatal("call did not return (hang)")
	}
}

func okExec(v any) async.Executable {
	return func(context.Context) (any, error) { return v, nil }
}

func TestAllEmptyInput(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.All(context.Background())
		if err != nil || len(vals) != 0 {
			t.Errorf("All() = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestTakeEmptyInput(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.Take(context.Background(), 3)
		if err != nil || len(vals) != 0 {
			t.Errorf("Take(3) no execs = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestTakeZero(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.Take(context.Background(), 0, okExec(1), okExec(2))
		if err != nil || len(vals) != 0 {
			t.Errorf("Take(0) = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestTakeNegative(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.Take(context.Background(), -1, okExec(1))
		if err != nil || len(vals) != 0 {
			t.Errorf("Take(-1) = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestLastEmptyInput(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.Last(context.Background(), 2)
		if err != nil || len(vals) != 0 {
			t.Errorf("Last(2) no execs = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestLastNegative(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		vals, err := async.Last(context.Background(), -1, okExec(1))
		if err != nil || len(vals) != 0 {
			t.Errorf("Last(-1) = %v, %v; want empty, nil", vals, err)
		}
	})
}

func TestWaterfallEmptyInput(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		val, err := async.Waterfall(context.Background())
		if err != nil || val != nil {
			t.Errorf("Waterfall() = %v, %v; want nil, nil", val, err)
		}
	})
}

func TestIteratorNegativeMaxGoroutines(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		in := []int{1, 2, 3}
		out := async.Mapper[int, int]{MaxGoroutines: -1}.Map(in, func(i *int) int { return *i * 2 })
		for i, v := range out {
			if v != in[i]*2 {
				t.Errorf("Map with MaxGoroutines=-1 skipped work: %v", out)
				return
			}
		}
	})
}

func TestEmptyInputHelpers(t *testing.T) {
	runWithin(t, 2*time.Second, func() {
		if r := async.Map([]int{}, func(i *int) int { return *i }); len(r) != 0 {
			t.Errorf("Map empty = %v", r)
		}
		if r, err := async.MapErr([]int(nil), func(i *int) (int, error) { return *i, nil }); len(r) != 0 || err != nil {
			t.Errorf("MapErr empty = %v, %v", r, err)
		}
		async.ForEach([]int{}, func(*int) {})
		p := async.NewPool().WithMaxGoroutines(2)
		p.Wait()
		if r := async.NewWithResults[int]().Wait(); len(r) != 0 {
			t.Errorf("ResultPool empty = %v", r)
		}
		async.NewStream().Wait()
	})
}
