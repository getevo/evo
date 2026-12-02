package storage

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPoolConcurrentAccess(t *testing.T) {
	dir := "fs://" + filepath.ToSlash(t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tag := fmt.Sprintf("pool-concurrent-%d", i)
			if _, err := NewStorageInstance(tag, dir); err != nil {
				t.Error(err)
			}
			_ = GetStorage(tag)
			for range Instances() {
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < 50; i++ {
		if GetStorage(fmt.Sprintf("pool-concurrent-%d", i)) == nil {
			t.Fatalf("storage %d not registered", i)
		}
	}
}

func TestPoolDuplicateTagConcurrent(t *testing.T) {
	dir := "fs://" + filepath.ToSlash(t.TempDir())
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := NewStorageInstance("pool-dup", dir); err == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("%d registrations of the same tag succeeded, want 1", ok.Load())
	}
}
