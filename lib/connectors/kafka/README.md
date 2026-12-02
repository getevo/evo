# kafka

The Kafka connector is a [pubsub](../../pubsub/README.md) driver for Apache Kafka. It is built on [segmentio/kafka-go](https://github.com/segmentio/kafka-go).
It does pub/sub only, not cache.

```yaml
# config.yml
KAFKA:
  BROKERS: localhost:9092
```

```go
import (
    "fmt"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/kafka"
    "github.com/getevo/evo/v2/lib/pubsub"
)

func main() {
    evo.Setup()
    pubsub.SetDefaultDriver(kafka.Driver)

    pubsub.Subscribe("orders", func(topic string, message []byte, driver pubsub.Interface) {
        fmt.Println("got", string(message))
    })

    pubsub.Publish("orders", map[string]int{"id": 42})
    evo.Run()
}
```

## Settings

All keys are under `KAFKA`. Only `BROKERS` is required. If you leave a key out, kafka-go's own default is used.

| Key | Example | What it does |
|---|---|---|
| `BROKERS` | `k1:9092,k2:9092` | Brokers, comma separated. Required. |
| `COMPRESSION` | `gzip` | `gzip`, `snappy`, `lz4`, `zstd`. Unset means none. |
| `BALANCER` | `Hash` | `MurMur2`, `CRC32`, `Hash`, `LeastBytes`, `RoundRobin`. Unset means kafka-go's default (round robin). |
| `REQUIRE_ACKS` | `RequireAll` | `RequireNone`, `RequireOne`, `RequireAll`. |
| `MaxAttempts` | `10` | Tries to send a message. |
| `BatchSize` | `100` | Messages buffered before a send. |
| `BatchBytes` | `1048576` | Max request size in bytes. |
| `BatchTimeout` | `1s` | How often a partial batch is sent. |
| `ReadTimeout` | `10s` | Producer read timeout. |
| `WriteTimeout` | `10s` | Producer write timeout. |
| `ASYNC_WRITE` | `true` | `true` makes `Publish` return at once, without waiting for Kafka. Unset means `false` (wait). |

These settings apply to producers. Each topic gets its own producer, made on the first `Publish`.

## Consumer options

By default a consumer has no group ID. kafka-go then reads one partition (partition 0) and doesn't save offsets. For real work, pass a group ID:

```go
import kafkalib "github.com/getevo/evo/v2/lib/connectors/kafka/lib/kafka"

cfg := kafkalib.NewConsumerConfig().GroupID("billing").StartOffset(-2) // -2 = first offset
kafka.Driver.Subscribe("orders", handler, cfg)
```

The config is only used when the first callback for a topic is added. Later `Subscribe` calls on the same topic just add callbacks.

## Topic prefix

```go
kafka.Driver.SetPrefix("myapp.")                      // "orders" becomes "myapp.orders"
kafka.Driver.Publish("audit", data, kafka.IgnorePrefix) // skip the prefix once
```

`kafka.IgnorePrefix` is the int `1`. Any plain `1` in the params has the same effect.

## Shutdown

The connector registers a [shutdown](../../shutdown/README.md) hook. When the app stops, it stops every consumer, then flushes and closes every producer. So messages buffered by async writes are sent before exit.

You can also close things yourself with the lower level types in `lib/kafka`: `Consumer.Close()` stops the read loop, and `Producer.Close()` flushes and closes the writer.

## Low level client

`kafka.Client` (set after `Register`) can manage topics:

```go
topics, err := kafka.Client.Topics()
err = kafka.Client.CreateTopic("orders", 1, 3) // replicas, partitions
```

Note: `Client.Topics`, `Partitions` and `CreateTopic` don't add the prefix.
