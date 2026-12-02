package scheduler

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestConcurrentStartAndTick starts jobs from many goroutines while the ticker
// goroutine is iterating the job list and flipping Running flags. Run with -race.
func TestConcurrentStartAndTick(t *testing.T) {
	var runs atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			CreateJob("job", "*", func(job *Job) error {
				runs.Add(1)
				return nil
			}).Start()
			time.Sleep(10 * time.Millisecond)
		}()
	}
	wg.Wait()
	deadline := time.Now().Add(3 * time.Second)
	for runs.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if runs.Load() == 0 {
		t.Fatal("no job ran")
	}
}
