package kafka

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// Nothing listens on 127.0.0.1:1, so the reader just retries; no broker needed.
const noBroker = "127.0.0.1:1"

func TestConsumerCloseStopsLoop(t *testing.T) {
	c := NewConsumer(noBroker, "evo-test")
	c.Close()
	select {
	case <-c.done:
	case <-time.After(3 * time.Second):
		t.Fatal("consumer read loop still running after Close")
	}
	c.Close() // second Close must not panic
}

// OnMessage/OnError are called after NewConsumer has started the read loop,
// so registration and dispatch must not race. Run with -race.
func TestConsumerHandlersConcurrent(t *testing.T) {
	c := NewConsumer(noBroker, "evo-test")
	defer c.Close()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			c.OnMessage(func(Message) {})
			c.OnError(func(error) bool { return true })
		}()
		go func() {
			defer wg.Done()
			c.handle(Message{Value: []byte("x")})
			c.handleError(errors.New("x"))
		}()
	}
	wg.Wait()
}
