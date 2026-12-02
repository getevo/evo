package kafka

import (
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/connectors/kafka/lib/kafka"
	"github.com/getevo/evo/v2/lib/settings"
)

// Producer settings must reach the kafka writer.
func TestProducerSettingsApplied(t *testing.T) {
	old := Client
	Client = kafka.NewClient("127.0.0.1:1")
	t.Cleanup(func() { closeAll(); Client = old })

	settings.Set("KAFKA.ReadTimeout", "3s")
	settings.Set("KAFKA.WriteTimeout", "4s")
	settings.Set("KAFKA.BatchTimeout", "7s")
	settings.Set("KAFKA.COMPRESSION", "lz4")

	w := getProducer("evo-test-settings").Writer
	if w.ReadTimeout != 3*time.Second {
		t.Errorf("ReadTimeout = %v, want 3s", w.ReadTimeout)
	}
	if w.WriteTimeout != 4*time.Second {
		t.Errorf("WriteTimeout = %v, want 4s", w.WriteTimeout)
	}
	if w.BatchTimeout != 7*time.Second {
		t.Errorf("BatchTimeout = %v, want 7s", w.BatchTimeout)
	}
	if w.Compression != kafka.Lz4 {
		t.Errorf("Compression = %v, want lz4", w.Compression)
	}
}
