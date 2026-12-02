package tpl

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// TestTitleConcurrent renders the title modifier and the title() builtin from
// many goroutines. A shared cases.Caser is not safe for concurrent use; run with
// -race to catch it reliably, or rely on output mismatches without it.
func TestTitleConcurrent(t *testing.T) {
	inputs := []string{
		"hello world", "the quick brown fox", "ﬁnish ǆungla",
		"a", "go is fun to write", strings.Repeat("abc def ", 50),
	}
	want := make([]string, len(inputs))
	for i, in := range inputs {
		want[i] = Render("$s|title", Pairs("s", in))
	}

	var wg sync.WaitGroup
	errs := make(chan string, 100)
	for g := 0; g < 32; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for n := 0; n < 300; n++ {
				i := (g + n) % len(inputs)
				if got := Render("$s|title", Pairs("s", inputs[i])); got != want[i] {
					select {
					case errs <- fmt.Sprintf("modifier: got %q want %q", got, want[i]):
					default:
					}
				}
				if got := callFuncByName("title", inputs[i]); got != want[i] {
					select {
					case errs <- fmt.Sprintf("builtin: got %q want %q", got, want[i]):
					default:
					}
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func callFuncByName(name string, arg string) string {
	rf, ok := lookupFunc(name)
	if !ok {
		return ""
	}
	return callFunc(rf, []any{arg})
}
