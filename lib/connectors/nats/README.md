# nats

The NATS connector gives you two things over one NATS connection: a [pubsub](../../pubsub/README.md) driver and a [memo](../../memo/README.md) key-value driver (JetStream KV).

```yaml
# config.yml
NATS:
  SERVER: nats://localhost:4222
```

```go
import (
    "fmt"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/nats"
    "github.com/getevo/evo/v2/lib/pubsub"
)

func main() {
    evo.Setup()
    pubsub.SetDefaultDriver(nats.Driver) // connects here

    // wildcards work: "*" is one token, ">" is the rest
    pubsub.Subscribe("orders.*", func(topic string, message []byte, driver pubsub.Interface) {
        fmt.Println(topic, string(message)) // topic is the real subject, e.g. orders.created
    })

    pubsub.Publish("orders.created", map[string]int{"id": 42})
    evo.Run()
}
```

Use it as a KV store:

```go
memo.SetDefaultDriver(nats.Driver)
memo.Set("session:abc", data)      // "default" bucket
memo.Set("token", tok, "auth")     // "auth" bucket (a plain string picks the bucket)
```

## Good to know

- Wildcard subscriptions (`orders.*`, `orders.>`) reach your callback. The callback gets the real subject.
- `nats.Queue("workers")` in `Subscribe` makes a queue group. Each message goes to one member only.
- `nats.WithJetStream` in `Publish` uses JetStream publish and waits for the server to store it.
- `NATS.MAX_RECONNECT: -1` means reconnect forever.
- On shutdown the connector drains the connection, so in-flight messages finish first.
- KV has no TTL per key, no Increment, no Flush. A `time.Duration` you pass is ignored.

## Minimal settings

```yaml
NATS:
  SERVER: nats://n1:4222,nats://n2:4222
  MAX_RECONNECT: -1
  CREDENTIALS: /etc/nats/app.creds
```

## Full guide

All settings, auth, TLS, KV buckets and limits: [docs/nats.md](../../../docs/nats.md).
