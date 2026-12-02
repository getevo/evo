package kafka

import (
	"context"
	"errors"
	"testing"
	"time"
)

// WriteWithContext must honour its ctx argument.
func TestWriteWithContextHonoursCtx(t *testing.T) {
	p := NewProducer(noBroker, "evo-test")
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { done <- p.WriteWithContext(ctx, Message{Value: []byte("x")}) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("WriteWithContext ignored the cancelled ctx")
	}
}
