# memo

`memo` is a small key-value cache API. You call `memo.Set` and `memo.Get`, and a driver stores the data.
The driver can be in memory, Redis, or NATS JetStream KV. You can swap the driver without changing your code.

```go
import (
    "time"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/redis"
    "github.com/getevo/evo/v2/lib/memo"
)

func main() {
    evo.Setup()
    memo.SetDefaultDriver(redis.Driver) // after evo.Setup()

    memo.Set("user:1", User{Name: "Alice"}, 10*time.Minute)

    var u User
    if memo.Get("user:1", &u) {
        // found
    }
    evo.Run()
}
```

Values go through a serializer (JSON by default for Redis and NATS) on the way in and out. So you can store structs, maps, numbers and strings.

## Drivers

| Driver | Import | Notes |
|---|---|---|
| memory | `lib/memo/drivers/memory` | Default. Lives in the process. Has bugs, see [Known issues](#known-issues). |
| redis | `lib/connectors/redis` | Full support, TTL per key. See [redis](../connectors/redis/README.md). |
| nats | `lib/connectors/nats` | JetStream KV. No TTL per key, no Increment. See [nats](../connectors/nats/README.md). |

`evo.Setup()` calls `memo.Register()`, and that sets the memory driver as the default. So set your own default after `evo.Setup()`, not before. If you do it before, Setup puts memory back.

```go
memo.SetDefaultDriver(redis.Driver) // add it and make it the default
memo.AddDriver(nats.Driver)         // add it, keep the current default
memo.Use("nats").Set("k", "v")      // use a driver by name
d, ok := memo.Driver("redis")       // same, with a found flag
fmt.Println(memo.DriverName())      // name of the default
```

`AddDriver` calls the driver's `Register()` once. If that fails (for example Redis is down), the app stops with `log.Fatal`.

## Options

Every call takes extra `params ...any`. Two kinds are read:

- a `time.Duration`: how long the key lives. No duration means "no expiry" (`memo.PERMANENT`, which is `-1`).
- a bucket: `kv.Bucket("name")` or a plain `string`. The key becomes `name.key` (Redis, memory) or goes into that KV bucket (NATS).

```go
import "github.com/getevo/evo/v2/lib/memo/kv"

memo.Set("token", tok, 30*time.Minute, kv.Bucket("auth"))
memo.Get("token", &tok, kv.Bucket("auth"))
```

## Functions

```go
memo.Set(key, value, params...) error            // store, replace if it exists
memo.SetRaw(key, []byte, params...) error        // store bytes as they are
memo.Get(key, &out, params...) bool              // false on a miss
memo.GetRaw(key, params...) ([]byte, bool)
memo.GetWithExpiration(key, &out) (time.Time, bool)
memo.GetRawWithExpiration(key) ([]byte, time.Time, bool)
memo.Replace(key, value, params...) bool         // only if the key already exists
memo.Increment(key, n) (int64, error)
memo.Decrement(key, n) (int64, error)
memo.Delete(key) error
memo.Expire(key, time.Time) error                // set a new expiry time
memo.ItemCount() int64
memo.Flush() error                               // delete everything
memo.SetPrefix("myapp:")                         // key prefix (redis only)
memo.DefaultDriver() memo.Interface
```

A zero `time.Time` from `GetWithExpiration` means the key has no expiry.

## Write your own driver

Implement `memo.Interface` (see `interface.go`) and pass it to `memo.SetDefaultDriver`.

## Settings

The memory driver reads one key:

```yaml
CACHE:
  MEMORY_JANITOR_INTERVAL: 1m   # how often expired keys are removed
```

If you don't set it, you get a warning at startup (`Invalid CACHE.MEMORY_JANITOR_INTERVAL value=""`) and it uses `1m`. The warning is harmless. Set the key to get rid of it.

## Known issues

The memory driver (the default) has real bugs today. For anything serious, use Redis.

1. No serializer. The memory driver starts with no serializer, so the first `memo.Set` panics with a nil pointer error. Set one yourself after `evo.Setup()`:

   ```go
   import "github.com/getevo/evo/v2/lib/serializer"

   memo.DefaultDriver().SetSerializer(serializer.JSON)
   ```

   This also hits `curl.Cache`, because it uses the default memo driver.
2. Keys with no expiry vanish. If you don't pass a duration, the key expires within about one second. Always pass a duration, like `memo.Set("k", v, time.Hour)`.
3. `GetRaw` says "not found" on a hit. It returns the data but `false`. Because `Replace` uses `GetRaw`, `Replace` never succeeds.
4. `Increment` and `Decrement` on a new key return `0`, store `1` no matter what `n` is, and the stored key is already expired. On a key that exists and is alive, they work.
5. `ItemCount` always returns `0`. `SetPrefix` does nothing.
