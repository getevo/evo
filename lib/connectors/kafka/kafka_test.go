package kafka

import (
	"fmt"
	"sync"
	"testing"

	"github.com/getevo/evo/v2/lib/connectors/kafka/lib/kafka"
	"github.com/getevo/evo/v2/lib/pubsub"
)

// Subscribe, dispatch and producer creation touch shared maps from many
// goroutines. No broker is needed: nothing is read or written. Run with -race.
func TestConcurrentSubscribeAndProducers(t *testing.T) {
	old := Client
	Client = kafka.NewClient("127.0.0.1:1")
	t.Cleanup(func() { closeAll(); Client = old })

	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		topic := fmt.Sprintf("evo-test-%d", i%4)
		wg.Add(3)
		go func() {
			defer wg.Done()
			Driver.Subscribe(topic, func(string, []byte, pubsub.Interface) {})
		}()
		go func() {
			defer wg.Done()
			dispatch(topic, []byte("x"), Driver)
		}()
		go func() {
			defer wg.Done()
			if getProducer(topic) == nil {
				t.Error("nil producer")
			}
		}()
	}
	wg.Wait()

	if a, b := getProducer("evo-test-0"), getProducer("evo-test-0"); a != b {
		t.Error("getProducer created two producers for one topic")
	}
}
