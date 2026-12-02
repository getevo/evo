# Redis Connector

The Redis connector (`lib/connectors/redis`) gives you a cache, a key-value store and pub/sub, all on one Redis client. It works with a single server or a cluster.

## Setup

Add the driver after `evo.Setup()`, because it reads its settings when it connects:

```go
import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/redis"
    "github.com/getevo/evo/v2/lib/memo"
    "github.com/getevo/evo/v2/lib/pubsub"
)

func main() {
    evo.Setup()

    memo.SetDefaultDriver(redis.Driver)   // use Redis for memo.Set / memo.Get
    pubsub.SetDefaultDriver(redis.Driver) // and for pubsub.Publish / Subscribe

    evo.Run()
}
```

Both calls run `redis.Driver.Register()` once. It connects and sends a `PING`. If that fails, the app stops with `log.Fatal`.

Don't pass `redis.Driver` to `evo.Setup()`. Setup only takes database drivers and ignores everything else.

You can also call `redis.Driver` directly. It has a few extras the shared API doesn't: `SetNX`, `Exists`, `Keys` and `UnsubscribeAll`.

## Configuration

All keys are under `CACHE`.

| Key | Default | What it does |
|---|---|---|
| `CACHE.REDIS_ADDRESS` | none, required | Server address. Several, comma separated, means cluster mode. |
| `CACHE.REDIS_PREFIX` | empty | Added to every key and every pub/sub topic. |
| `CACHE.REDIS_PASSWORD` | empty | Password, if your server needs one. |
| `CACHE.REDIS_DB` | `0` | Database number. Single server only. |
| `CACHE.REDIS_DIAL_TIMEOUT` | `5s` | Time to open a connection. |
| `CACHE.REDIS_READ_TIMEOUT` | `3s` | Time for a read. |
| `CACHE.REDIS_WRITE_TIMEOUT` | `3s` | Time for a write. |

### config.yml

Write the keys with underscores, exactly as in the table. `RedisAddress` would not be found.

```yaml
CACHE:
  REDIS_ADDRESS: "localhost:6379"
  REDIS_PREFIX: "myapp:"
  REDIS_PASSWORD: "secret"
  REDIS_DB: 0
  REDIS_DIAL_TIMEOUT: "5s"
  REDIS_READ_TIMEOUT: "3s"
  REDIS_WRITE_TIMEOUT: "3s"
```

Env vars work too: `CACHE_REDIS_ADDRESS=localhost:6379`.

### Cluster mode

Give more than one address and the connector uses a cluster client:

```yaml
CACHE:
  REDIS_ADDRESS: "redis-1:6379,redis-2:6379,redis-3:6379"
  REDIS_PASSWORD: "secret"
```

`REDIS_DB` is ignored in cluster mode.

---

## Key-value cache

### Set

```go
redis.Driver.Set("user:1", user)                         // no expiry
redis.Driver.Set("session:abc", data, 30*time.Minute)    // expires in 30 minutes
redis.Driver.Set("token", tok, kv.Bucket("auth"), time.Hour) // key is stored as "auth.token"
```

Values are turned into JSON by default. `kv` is `github.com/getevo/evo/v2/lib/memo/kv`. A plain string param also works as the bucket.

With no duration, the key is permanent. If the key had a TTL before, `Set` removes it.

### SetRaw

Store bytes as they are, with no JSON step:

```go
redis.Driver.SetRaw("raw:key", []byte("binary data"))
redis.Driver.SetRaw("raw:key", []byte("binary data"), 10*time.Minute)
```

### SetNX: set only if missing

Returns `true` if the key was written, `false` if it was already there. It's a one-step operation, so it works as a simple lock:

```go
ok, err := redis.Driver.SetNX("lock:payment:42", "locked", 30*time.Second)
if !ok {
    // someone else has the lock
}
```

### Replace: set only if it exists

```go
ok := redis.Driver.Replace("session:abc", newData)                // keeps the current TTL
ok = redis.Driver.Replace("session:abc", newData, 10*time.Minute) // sets a new TTL
```

Returns `false` if the key doesn't exist.

### Get

```go
var user User
if !redis.Driver.Get("user:1", &user) {
    // not found
}

data, found := redis.Driver.GetRaw("raw:key")
```

### Get with the expiry time

A zero `time.Time` means the key has no expiry.

```go
var user User
expireAt, found := redis.Driver.GetWithExpiration("user:1", &user)
if found && !expireAt.IsZero() {
    fmt.Println("expires at", expireAt)
}

data, expireAt, found := redis.Driver.GetRawWithExpiration("raw:key")
```

### Exists

```go
if redis.Driver.Exists("session:abc") {
    // still active
}
```

### Delete and Expire

```go
err := redis.Driver.Delete("user:1")
err = redis.Driver.Expire("session:abc", time.Now().Add(10*time.Minute)) // new expiry time
```

### Keys

Find keys with a pattern. It uses Redis `SCAN`, so it doesn't block the server.

```go
keys, err := redis.Driver.Keys("*")
keys, err = redis.Driver.Keys("session:*")
```

The prefix is added to your pattern, and the keys you get back include the prefix. In cluster mode you only get keys from one node.

### Flush and ItemCount

```go
err := redis.Driver.Flush()        // delete all keys in this database
count := redis.Driver.ItemCount()  // number of keys in this database
```

`Flush` deletes everything in the database, not just keys with your prefix. Be careful if other apps share it.

---

## Increment / Decrement

```go
n, err := redis.Driver.Increment("page:views", 1)
n, err = redis.Driver.Decrement("credits:user:42", 5)
```

If the key doesn't exist, Redis starts from 0. `n` can be any int, uint or float type. Floats are cut to whole numbers.

---

## Pub/Sub

### Publish

```go
err := redis.Driver.Publish("events.order", order)                  // value goes through JSON
err = redis.Driver.PublishBytes("events.order", []byte(`{"id":1}`)) // bytes as they are
```

### Subscribe

```go
redis.Driver.Subscribe("events.order", func(topic string, message []byte, driver pubsub.Interface) {
    var order Order
    driver.Unmarshal(message, &order)
    fmt.Println("got order", order.ID)
})
```

- You can add many callbacks to one topic. Each message runs each callback in its own goroutine.
- Only one Redis subscription runs per topic, no matter how many callbacks you add.
- Patterns like `events.*` are not supported. The topic must match exactly.
- The `topic` your callback gets includes the prefix.

### UnsubscribeAll

Remove every callback for a topic and stop listening:

```go
redis.Driver.UnsubscribeAll("events.order")
```

### Reconnect

If the connection drops, the subscriber waits 2 seconds and subscribes again. You don't need to do anything.

---

## Serializer

JSON is the default. To switch:

```go
import "github.com/getevo/evo/v2/lib/serializer"

redis.Driver.SetSerializer(serializer.Binary)
```

This changes how values are stored for both the cache and pub/sub.

---

## The raw client

`redis.Client` is the go-redis `UniversalClient`. Use it for anything the driver doesn't cover. It is `nil` until `Register()` has run.

```go
import (
    goredis "github.com/go-redis/redis/v8"
    "github.com/getevo/evo/v2/lib/connectors/redis"
)

ctx := context.Background()

pipe := redis.Client.Pipeline()
pipe.Set(ctx, "k1", "v1", 0)
pipe.Set(ctx, "k2", "v2", 0)
_, _ = pipe.Exec(ctx)

redis.Client.HSet(ctx, "user:1", "name", "Alice", "age", 30)
name, _ := redis.Client.HGet(ctx, "user:1", "name").Result()

redis.Client.ZAdd(ctx, "leaderboard", &goredis.Z{Score: 9500, Member: "alice"})
```

The raw client does not add the prefix.

---

## Cluster mode notes

| Operation | In cluster mode |
|---|---|
| `Flush` | Only the connected node |
| `ItemCount` | Only the connected node |
| `Keys` | Only the connected node |
| `REDIS_DB` | Ignored |

---

## See also

- [Configuration](configuration.md)
- [memo](../lib/memo/README.md)
- [pubsub](../lib/pubsub/README.md)
