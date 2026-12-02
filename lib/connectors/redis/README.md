# redis

The Redis connector is a cache driver for [memo](../../memo/README.md) and a [pubsub](../../pubsub/README.md) driver, both on one Redis client.
It works with a single Redis server or a cluster.

```yaml
# config.yml
CACHE:
  REDIS_ADDRESS: localhost:6379
```

```go
import (
    "time"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/redis"
    "github.com/getevo/evo/v2/lib/memo"
)

func main() {
    evo.Setup()
    memo.SetDefaultDriver(redis.Driver) // connects and pings here

    memo.Set("session:abc", session, 30*time.Minute)

    var s Session
    if memo.Get("session:abc", &s) {
        // hit
    }
    evo.Run()
}
```

## Good to know

- `Set` with no duration makes the key permanent. It also removes any old TTL on that key.
- `Replace` changes a key only if it exists. With no duration it keeps the key's current TTL.
- `redis.Driver.SetNX(key, v, ttl)` sets a key only if it's missing. Good for simple locks.
- `CACHE.REDIS_ADDRESS` is required. Put several addresses, comma separated, for cluster mode.
- `CACHE.REDIS_PREFIX` is added to every key and every pub/sub topic.

## Full guide

All settings, every method, pub/sub and cluster notes: [docs/redis.md](../../../docs/redis.md).
