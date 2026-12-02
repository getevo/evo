# pubsub

`pubsub` lets one part of your app send a message on a topic and other parts (or other apps) receive it.
It is only an API. A driver does the real work: Redis, NATS, or Kafka.

```go
import (
    "fmt"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/nats"
    "github.com/getevo/evo/v2/lib/pubsub"
)

type Order struct {
    ID int `json:"id"`
}

func main() {
    evo.Setup()
    pubsub.SetDefaultDriver(nats.Driver) // after evo.Setup(), it reads settings

    pubsub.Subscribe("orders.created", func(topic string, message []byte, driver pubsub.Interface) {
        var o Order
        driver.Unmarshal(message, &o)
        fmt.Println("new order", o.ID)
    })

    pubsub.Publish("orders.created", Order{ID: 42})
    evo.Run()
}
```

`Publish` turns the value into bytes with the driver's serializer (JSON by default). In the callback, use `driver.Unmarshal` to turn the bytes back.

## Drivers

| Driver | Import | Settings |
|---|---|---|
| nats | `lib/connectors/nats` | [nats](../connectors/nats/README.md) |
| redis | `lib/connectors/redis` | [redis](../connectors/redis/README.md) |
| kafka | `lib/connectors/kafka` | [kafka](../connectors/kafka/README.md) |

```go
pubsub.SetDefaultDriver(nats.Driver) // add it and make it the default
pubsub.AddDriver(redis.Driver)       // add it; the first one added becomes the default
pubsub.Use("redis").Publish("t", data)
d, ok := pubsub.Driver("kafka")
fmt.Println(pubsub.DriverName())
```

`AddDriver` calls the driver's `Register()` once, which reads settings and connects. If it fails, the app stops with `log.Fatal`. So add drivers after `evo.Setup()`.

There is no default driver until you add one. Calling `pubsub.Publish` or `pubsub.Subscribe` before that panics.

## Functions

```go
pubsub.Subscribe(topic, callback, params...)
pubsub.Publish(topic, value, params...) error       // value goes through the serializer
pubsub.PublishBytes(topic, []byte, params...) error // bytes are sent as they are
pubsub.SetPrefix("myapp.")                          // prefix added to every topic
```

Good to know:

- Each message runs every callback in its own goroutine. Don't assume order.
- You can subscribe to the same topic many times. All callbacks get each message.
- The `topic` passed to the callback includes the prefix.
- `params` are driver options, like `nats.Queue("workers")` or `nats.IgnorePrefix`. Each driver README lists them.

## Change the serializer

```go
import "github.com/getevo/evo/v2/lib/serializer"

nats.Driver.SetSerializer(serializer.Binary) // or serializer.JSON (default)
```

You can also build one with `serializer.New(marshalFunc, unmarshalFunc)`.

## Write your own driver

Implement `pubsub.Interface` (see `inteface.go`) and pass it to `pubsub.AddDriver`.
