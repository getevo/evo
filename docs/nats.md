# NATS Connector

The NATS connector (`lib/connectors/nats`) uses one NATS connection for two jobs:

- Pub/Sub: it implements `pubsub.Interface`, so you can send and receive messages.
- Key/Value store: it implements `memo.Interface` on top of JetStream KV.

```go
import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/nats"
    "github.com/getevo/evo/v2/lib/pubsub"
)

func main() {
    evo.Setup()
    pubsub.SetDefaultDriver(nats.Driver)

    pubsub.Subscribe("orders.created", func(topic string, message []byte, driver pubsub.Interface) {
        var order Order
        driver.Unmarshal(message, &order)
    })
    pubsub.Publish("orders.created", Order{ID: 1})

    evo.Run()
}
```

Add the driver after `evo.Setup()`. `pubsub.SetDefaultDriver`, `pubsub.AddDriver`, `memo.SetDefaultDriver` and `memo.AddDriver` all call `nats.Driver.Register()`, which reads the settings and connects. If the connection fails, the app stops with `log.Fatal`.

---

## Configuration

All keys are under `NATS`. Put them in `config.yml`:

```yaml
NATS:
  SERVER: nats://nats1:4222,nats://nats2:4222
  MAX_RECONNECT: -1
  RECONNECT_WAIT: 5s
  CREDENTIALS: /etc/nats/app.creds
  DEFAULT_BUCKET: myapp
```

Or use env vars, like `NATS_SERVER=nats://nats1:4222`.

Write the keys with underscores, exactly as shown. `MaxReconnect` would not be found.

| Key | Example | If you leave it out |
|---|---|---|
| `NATS.SERVER` | `nats://n1:4222,nats://n2:4222` | `nats://127.0.0.1:4222` |
| `NATS.MAX_RECONNECT` | `-1` (forever) | 60 (nats.go default) |
| `NATS.RECONNECT_WAIT` | `5s` | 2s |
| `NATS.CONNECT_TIMEOUT` | `5s` | 2s |
| `NATS.DRAIN_TIMEOUT` | `30s` | 30s |
| `NATS.RANDOMIZE` | `true` | off: servers are tried in the order you wrote them |
| `NATS.DEFAULT_BUCKET` | `myapp` | `default` |

`MAX_RECONNECT: -1` means "reconnect forever".

### Authentication

Only one method is used. The first one that is set wins, in this order:

| Key | What it is |
|---|---|
| `NATS.CREDENTIALS` | Path to a `.creds` file (JWT + NKey) |
| `NATS.NKEY_FILE` | Path to an NKey seed file |
| `NATS.TOKEN` | A token |
| `NATS.USERNAME` + `NATS.PASSWORD` | User and password |

### TLS

| Key | What it is |
|---|---|
| `NATS.TLS_CERT` | Client certificate (PEM). Needs `TLS_KEY` too. |
| `NATS.TLS_KEY` | Client key (PEM) |
| `NATS.TLS_CA` | CA certificate to check the server (PEM) |

---

## Pub/Sub

### Subscribe

```go
pubsub.Subscribe("orders.created", func(topic string, message []byte, driver pubsub.Interface) {
    var order Order
    driver.Unmarshal(message, &order)
})
```

Each message runs each callback in its own goroutine.

### Wildcards

NATS wildcards work. `*` matches one token, `>` matches everything after it. The `topic` passed to your callback is the real subject of the message.

```go
pubsub.Subscribe("orders.*", func(topic string, message []byte, driver pubsub.Interface) {
    fmt.Println(topic) // orders.created, orders.paid, ...
})
```

### Queue groups (load balancing)

All members of a queue group share the work. Each message goes to only one of them.

```go
nats.Driver.Subscribe("orders.created", handler, nats.Queue("workers"))
```

### Publish

```go
pubsub.Publish("orders.created", order)                    // value goes through the serializer
pubsub.PublishBytes("orders.created", []byte(`{"id":1}`))  // bytes are sent as they are
```

Core NATS publish is "fire and forget". If nobody is listening, the message is lost.

### Publish with JetStream

```go
err := nats.Driver.Publish("orders.created", order, nats.WithJetStream)
```

The server confirms that it stored the message. You get an error if it didn't. The subject must belong to a JetStream stream on the server.

### Topic prefix

```go
nats.Driver.SetPrefix("myapp.") // "orders" becomes "myapp.orders"
```

Skip the prefix for one call:

```go
nats.Driver.Subscribe("system.events", handler, nats.IgnorePrefix)
nats.Driver.Publish("system.events", payload, nats.IgnorePrefix)
```

The prefix only applies to pub/sub topics, not to KV keys.

### Change the serializer

JSON is the default. To switch:

```go
import "github.com/getevo/evo/v2/lib/serializer"

nats.Driver.SetSerializer(serializer.Binary)
```

---

## JetStream Key/Value store

A bucket is created the first time you use it, with default settings. Call `CreateBucket` first if you need a TTL, replicas or history.

To pick a bucket, pass a plain string or `kv.Bucket(...)` from `lib/memo/kv`:

```go
import "github.com/getevo/evo/v2/lib/memo/kv"

nats.Driver.Set("user:1", user, kv.Bucket("users"))
nats.Driver.Set("user:1", user, "users") // same thing
```

Don't use `nats.Bucket(...)` here. The KV methods don't read it, so the value silently goes to the default bucket.

### Set and Get

```go
err := nats.Driver.Set("user:1", user, "users")
err = nats.Driver.SetRaw("blob:1", []byte("raw"), "users")

var u User
ok := nats.Driver.Get("user:1", &u, "users")
raw, ok := nats.Driver.GetRaw("blob:1", "users")
```

### Replace (only if the key exists)

```go
ok := nats.Driver.Replace("user:1", updatedUser, "users")
```

It returns `false` and changes nothing if the key isn't there. It uses the key's revision, so it also fails if someone else changed the key at the same moment.

### Delete

```go
err := nats.Driver.Delete("user:1", "users")
```

### Default bucket

With no bucket, the bucket from `NATS.DEFAULT_BUCKET` is used (`default` if unset):

```go
nats.Driver.Set("session:abc", sessionData)
```

### Create a bucket with your own settings

```go
import natsgo "github.com/nats-io/nats.go"

err := nats.Driver.CreateBucket(&natsgo.KeyValueConfig{
    Bucket:   "sessions",
    TTL:      24 * time.Hour, // every key in this bucket expires after 24h
    Replicas: 3,
    History:  5,              // keep the last 5 values per key
})
```

After this, `Set` and `Get` on `sessions` use this bucket.

### As the memo driver

```go
memo.SetDefaultDriver(nats.Driver)
memo.Set("k", "v", "sessions")
```

---

## Graceful shutdown

The connector registers a [shutdown](../lib/shutdown/README.md) hook. When `evo.Shutdown()` runs (or the app gets SIGINT / SIGTERM), it calls `Drain()` on the connection. Drain does two things:

- It sends any messages that are still waiting to go out.
- It lets active subscriptions finish the messages they already got.

`NATS.DRAIN_TIMEOUT` sets how long drain may take. Keep in mind that evo's whole shutdown has 5 seconds before it exits.

---

## Raw access

The connection and the JetStream context are exported:

```go
msg, err := nats.Connection.Request("service.ping", nil, time.Second)
info, err := nats.JS.StreamInfo("MY_STREAM")
```

Both are `nil` until `Register()` has run.

---

## Limits

JetStream KV can't do these `memo.Interface` methods. They return an error, `false` or `0`, and log an error:

| Method | Why |
|---|---|
| `Expire`, `GetWithExpiration`, `GetRawWithExpiration` | No TTL per key. Use a bucket TTL with `CreateBucket`. |
| `Increment`, `Decrement` | Not supported |
| `ItemCount`, `Flush` | Not supported |

A `time.Duration` passed to `Set` is ignored.
