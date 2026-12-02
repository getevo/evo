package nats

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/pubsub"
	"github.com/getevo/evo/v2/lib/settings"
	"github.com/nats-io/nats.go"
)

func applyOptions(t *testing.T) nats.Options {
	t.Helper()
	opts, err := buildOptions()
	if err != nil {
		t.Fatal(err)
	}
	o := nats.GetDefaultOptions()
	for _, opt := range opts {
		if err := opt(&o); err != nil {
			t.Fatal(err)
		}
	}
	return o
}

func TestMaxReconnectApplied(t *testing.T) {
	for _, want := range []int{-1, 0, 7} {
		settings.Set("NATS.MAX_RECONNECT", want)
		if got := applyOptions(t).MaxReconnect; got != want {
			t.Errorf("MAX_RECONNECT=%d: options.MaxReconnect = %d", want, got)
		}
	}
}

// A wildcard subscription receives messages whose Subject is the concrete
// subject ("orders.created"), not the subscribed pattern ("orders.*").
func TestWildcardHandlerDispatch(t *testing.T) {
	const topic = "test.orders.*"
	got := make(chan string, 1)
	listenersMu.Lock()
	listeners[topic] = []func(string, []byte, pubsub.Interface){
		func(subject string, _ []byte, _ pubsub.Interface) { got <- subject },
	}
	listenersMu.Unlock()
	defer func() {
		listenersMu.Lock()
		delete(listeners, topic)
		listenersMu.Unlock()
	}()

	subscriptionHandler(topic, Driver)(&nats.Msg{Subject: "test.orders.created", Data: []byte("x")})

	select {
	case s := <-got:
		if s != "test.orders.created" {
			t.Errorf("callback subject = %q, want concrete subject", s)
		}
	case <-time.After(time.Second):
		t.Fatal("wildcard subscriber callback never fired")
	}
}

// TestWildcardIntegration runs against a real server; set EVO_TEST_NATS_URL.
func TestWildcardIntegration(t *testing.T) {
	url := os.Getenv("EVO_TEST_NATS_URL")
	if url == "" {
		t.Skip("EVO_TEST_NATS_URL not set")
	}
	settings.Set("NATS.SERVER", url)
	if err := Driver.Register(); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var subjects []string
	got := make(chan struct{}, 2)
	Driver.Subscribe("it.orders.*", func(topic string, _ []byte, _ pubsub.Interface) {
		mu.Lock()
		subjects = append(subjects, topic)
		mu.Unlock()
		got <- struct{}{}
	})
	if err := Connection.Flush(); err != nil {
		t.Fatal(err)
	}
	_ = Driver.PublishBytes("it.orders.created", []byte("1"))
	_ = Driver.PublishBytes("it.orders.paid", []byte("2"))
	for i := 0; i < 2; i++ {
		select {
		case <-got:
		case <-time.After(3 * time.Second):
			t.Fatalf("wildcard subscriber got %v, want 2 messages", subjects)
		}
	}
}
