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
    memo.SetDefaultDriver(redis.Driver)

    memo.Set("user:1", User{Name: "Alice"}, 10*time.Minute)

    var u User
    if memo.Get("user:1", &u) {
        // found
    }
    evo.Run()
}
```

Values go through a serializer (JSON by default for every built-in driver) on the way in and out. So you can store structs, maps, numbers and strings.

## Drivers

| Driver | Import | Notes |
|---|---|---|
| memory | `lib/memo/drivers/memory` | Default. Lives in the process. See [Known issues](#known-issues). |
| redis | `lib/connectors/redis` | Full support, TTL per key. See [redis](../connectors/redis/README.md). |
| nats | `lib/connectors/nats` | JetStream KV. No TTL per key, no Increment. See [nats](../connectors/nats/README.md). |

`evo.Setup()` calls `memo.Register()`. That adds the memory driver and makes it the default only if no default is set yet. So you can set your own default before or after `evo.Setup()`.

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
memo.SetPrefix("myapp:")                         // key prefix (redis, memory)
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

If you don't set it, it uses `1m`. If you set it to something invalid or below `1s`, it logs a warning and uses `1m`.

## Known issues

The memory driver bugs listed here before are fixed: it now has a JSON serializer by default, keys with no duration never expire, `GetRaw` and `Replace` work, `Increment`/`Decrement` start a new key at 0 and add `n`, and `ItemCount` and `SetPrefix` work.

Still true for the memory driver:

- Data lives in the process. It is lost on restart and not shared between instances. Use Redis for that.
- Expiry has one-second precision.
