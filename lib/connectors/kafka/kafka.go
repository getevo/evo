package kafka

import (
	"github.com/getevo/evo/v2/lib/connectors/kafka/lib/kafka"
	"github.com/getevo/evo/v2/lib/pubsub"
	"github.com/getevo/evo/v2/lib/serializer"
	"github.com/getevo/evo/v2/lib/settings"
	"github.com/getevo/evo/v2/lib/shutdown"
	"sync"
)

var Driver = Kafka{}

var listeners = map[string][]func(topic string, message []byte, driver pubsub.Interface){}
var producers = map[string]*kafka.Producer{}
var consumers []*kafka.Consumer

// mu guards listeners, producers and consumers.
var mu sync.RWMutex
var _serializer = serializer.JSON

type Kafka struct{}

func (d Kafka) Subscribe(topic string, onMessage func(topic string, message []byte, driver pubsub.Interface), params ...any) {
	p := Parse(params)
	if !p.IgnorePrefix {
		topic = prefix + topic
	}
	mu.Lock()
	if _, ok := listeners[topic]; !ok {
		listeners[topic] = []func(topic string, message []byte, driver pubsub.Interface){onMessage}
		mu.Unlock()
		var configs []*kafka.ConsumerConfig
		for idx, _ := range params {
			if v, ok := params[idx].(kafka.ConsumerConfig); ok {
				configs = append(configs, &v)
				continue
			}
			if v, ok := params[idx].(*kafka.ConsumerConfig); ok {
				configs = append(configs, v)
			}
		}
		consumer := Client.NewConsumer(topic, configs...)
		consumer.OnMessage(func(message kafka.Message) {
			dispatch(topic, message.Value, d)
		})
		mu.Lock()
		consumers = append(consumers, consumer)
		mu.Unlock()
	} else {
		listeners[topic] = append(listeners[topic], onMessage)
		mu.Unlock()
	}

}

// dispatch calls every listener registered for topic.
func dispatch(topic string, message []byte, d Kafka) {
	mu.RLock()
	callbacks := make([]func(string, []byte, pubsub.Interface), len(listeners[topic]))
	copy(callbacks, listeners[topic])
	mu.RUnlock()
	for _, callback := range callbacks {
		go callback(topic, message, d)
	}
}

func (d Kafka) Publish(topic string, data any, params ...any) error {
	b, err := _serializer.Marshal(data)
	if err != nil {
		return err
	}
	return d.PublishBytes(topic, b, params...)
}

func (d Kafka) PublishBytes(topic string, message []byte, params ...any) error {
	p := Parse(params)
	if !p.IgnorePrefix {
		topic = prefix + topic
	}
	return getProducer(topic).Write(kafka.Message{
		Value: message,
	})
}

// getProducer returns the producer for topic, creating it on first use.
func getProducer(topic string) *kafka.Producer {
	mu.RLock()
	p, ok := producers[topic]
	mu.RUnlock()
	if ok {
		return p
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := producers[topic]; !ok {
		var config = kafka.ProducerConfig{}
		switch settings.Get("KAFKA.COMPRESSION").String() {
		case "gzip":
			config.Compression(kafka.Gzip)
		case "snappy":
			config.Compression(kafka.Snappy)
		case "lz4":
			config.Compression(kafka.Lz4)
		case "zstd":
			config.Compression(kafka.Zstd)
		}
		switch settings.Get("KAFKA.BALANCER").String() {
		case "MurMur2":
			config.Balancer(kafka.MurMur2)
		case "CRC32":
			config.Balancer(kafka.CRC32)
		case "Hash":
			config.Balancer(kafka.Hash)
		case "LeastBytes":
			config.Balancer(kafka.LeastBytes)
		case "RoundRobin":
			config.Balancer(kafka.RoundRobin)
		}
		switch settings.Get("KAFKA.REQUIRE_ACKS").String() {
		case "RequireNone":
			config.Ack(kafka.RequireNone)
		case "RequireOne":
			config.Ack(kafka.RequireOne)
		case "RequireAll":
			config.Ack(kafka.RequireAll)
		}
		readTimeout, err := settings.Get("KAFKA.ReadTimeout").Duration()
		if err == nil {
			config.ReadTimeout(readTimeout)
		}
		writeTimeout, err := settings.Get("KAFKA.WriteTimeout").Duration()
		if err == nil {
			config.WriteTimeout(writeTimeout)
		}

		batchTimeout, err := settings.Get("KAFKA.BatchTimeout").Duration()
		if err == nil {
			config.BatchTimeout(batchTimeout)
		}
		config.MaxAttempts(settings.Get("KAFKA.MaxAttempts").Int())
		config.BatchSize(settings.Get("KAFKA.BatchSize").Int())
		config.BatchBytes(settings.Get("KAFKA.BatchBytes").Int64())
		config.Async(settings.Get("KAFKA.ASYNC_WRITE").Bool())
		producers[topic] = Client.NewProducer(topic, &config)
	}
	return producers[topic]
}

var prefix = ""
var Client *kafka.Client

func (Kafka) Register() error {
	if Client != nil {
		return nil
	}
	settings.Register(
		settings.SettingDomain{
			Title:       "Kafka",
			Domain:      "KAFKA",
			Description: "Apache Kafka configurations",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "BROKERS",
			Title:       "Kafka Brokers",
			Description: "List of comma separated kafka brokers",
			Type:        "text",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "COMPRESSION",
			Title:       "Compression Method",
			Description: "Any of (none,gzip,snappy,lz4,zstd)",
			Type:        "select",
			Params:      "[none,gzip,snappy,lz4,zstd]",
			Value:       "none",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "BALANCER",
			Title:       "Balancer",
			Description: "Balancer strategy (MurMur2,CRC32,Hash,LeastBytes,RoundRobin)",
			Type:        "select",
			Value:       "RoundRobin",
			Params:      "[MurMur2,CRC32,Hash,LeastBytes,RoundRobin]",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "REQUIRE_ACKS",
			Title:       "Require Acks",
			Description: "Number of acknowledges from partition replicas required before receiving.",
			Type:        "select",
			Params:      "[RequireNone,RequireOne,RequireAll]",
			Value:       "RequireNone",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "MaxAttempts",
			Title:       "Max Attempts",
			Description: "Maximum number of attempts to send a message",
			Value:       "10",
			Type:        "number",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "BatchBytes",
			Title:       "Batch Bytes",
			Description: "Limit the maximum size of a request in bytes before being sent to a partition.",
			Type:        "number",
			Value:       "1048576",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "BatchSize",
			Title:       "Batch Size",
			Description: "Limit on how many messages will be buffered before being sent to a partition",
			Type:        "number",
			Value:       "100",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "BatchTimeout",
			Title:       "Batch Timeout",
			Description: "Time limit on how often incomplete message batches will be flushed to kafka",
			Type:        "duration",
			Value:       "1s",
			ReadOnly:    false,
			Visible:     true,
		},

		settings.Setting{
			Domain:      "KAFKA",
			Name:        "ReadTimeout",
			Title:       "Read Timeout",
			Description: "Timeout for read operations performed by the Writer.",
			Type:        "duration",
			Value:       "10s",
			ReadOnly:    false,
			Visible:     true,
		},

		settings.Setting{
			Domain:      "KAFKA",
			Name:        "WriteTimeout",
			Title:       "Write Timeout",
			Description: "Timeout for write operations performed by the Writer.",
			Type:        "duration",
			Value:       "10s",
			ReadOnly:    false,
			Visible:     true,
		},
		settings.Setting{
			Domain:      "KAFKA",
			Name:        "ASYNC_WRITE",
			Title:       "Async Write",
			Description: "Cause non blocking but untraceable writes",
			Type:        "select",
			Params:      "[true,false]",
			Value:       "false",
			ReadOnly:    false,
			Visible:     true,
		},
	)

	Client = kafka.NewClient(settings.Get("KAFKA.BROKERS").String())
	shutdown.Register(closeAll)

	return nil
}

// closeAll stops every consumer and flushes and closes every producer.
func closeAll() {
	mu.Lock()
	cs, ps := consumers, producers
	consumers, producers = nil, map[string]*kafka.Producer{}
	mu.Unlock()
	for _, c := range cs {
		c.Close()
	}
	for _, p := range ps {
		_ = p.Close()
	}
}

func (Kafka) Name() string {
	return "kafka"
}

// SetSerializer set data serialization method
func (Kafka) SetSerializer(v serializer.Interface) {
	_serializer = v
}

func (Kafka) SetPrefix(s string) {
	prefix = s
}

func (Kafka) Serializer() serializer.Interface {
	return _serializer
}

func (Kafka) Marshal(data any) ([]byte, error) {
	return _serializer.Marshal(data)
}

func (Kafka) Unmarshal(data []byte, v any) error {
	return _serializer.Unmarshal(data, v)
}
