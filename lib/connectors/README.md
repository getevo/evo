# connectors

Connectors are drivers that plug outside services into evo's [pubsub](../pubsub/README.md) and [memo](../memo/README.md) APIs.
You write your code against `pubsub` and `memo`, then pick the driver in `main`.

```go
import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/connectors/nats"
    "github.com/getevo/evo/v2/lib/connectors/redis"
    "github.com/getevo/evo/v2/lib/memo"
    "github.com/getevo/evo/v2/lib/pubsub"
)

func main() {
    evo.Setup()                          // loads config.yml first
    memo.SetDefaultDriver(redis.Driver)  // cache in Redis
    pubsub.SetDefaultDriver(nats.Driver) // messages over NATS
    evo.Run()
}
```

| Connector | pubsub | memo (cache / KV) | Settings domain |
|---|---|---|---|
| [redis](redis/README.md) | yes | yes, with TTL per key | `CACHE.REDIS_*` |
| [nats](nats/README.md) | yes | yes, JetStream KV, no TTL per key | `NATS.*` |
| [kafka](kafka/README.md) | yes | no | `KAFKA.*` |

## Rules that apply to all of them

- Add a driver after `evo.Setup()`. `Register()` reads settings, and Setup is what loads them. Setup also resets the memo default to the memory driver.
- `memo.AddDriver`, `memo.SetDefaultDriver`, `pubsub.AddDriver` and `pubsub.SetDefaultDriver` call `Register()` for you, once. If it fails, the app stops with `log.Fatal`.
- Every driver is a package variable named `Driver`. You can call it directly too, like `redis.Driver.SetNX(...)`, for features the shared API doesn't have.
- The default serializer is JSON. Change it with `Driver.SetSerializer(serializer.Binary)`.
- Settings come from `config.yml`, env vars or args. In YAML, write keys exactly as the code reads them, with underscores. `REDIS_ADDRESS` works, `RedisAddress` doesn't.

```yaml
CACHE:
  REDIS_ADDRESS: localhost:6379
NATS:
  SERVER: nats://localhost:4222
KAFKA:
  BROKERS: localhost:9092
```

Env vars work too: `NATS_SERVER=nats://localhost:4222`.
