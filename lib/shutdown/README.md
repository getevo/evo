# shutdown

`shutdown` keeps a list of functions to run when your app stops. Use it to close connections, flush buffers or save state.
Most of the time you call it through `evo.OnShutdown`.

```go
import "github.com/getevo/evo/v2"

func main() {
    evo.Setup()

    evo.OnShutdown(func() {
        db.Close()
    })

    evo.Run()
}
```

Press Ctrl+C and you'll see:

```
shutdown signal received. graceful shutdown in progress...
press Ctrl+C again to force kill
shutting down  /home/me/app/main.go:9
```

Each hook prints the file and line where it was registered, right before it runs. So if shutdown hangs, you can see which hook is stuck.

## How it works

- `evo.Run()` listens for `SIGINT` (Ctrl+C) and `SIGTERM`. When one arrives, it calls `evo.Shutdown()`.
- `evo.Shutdown()` runs all hooks first, then stops the HTTP server.
- Hooks run one after another, in the order you registered them.
- Hooks run only once, even if shutdown is called twice.
- The whole shutdown has 5 seconds. After that the app exits with code 1.
- A second Ctrl+C kills the app right away.
- A hook that panics is not caught. Keep hooks simple.

`evo.ShutdownWithTimeout(d)` and `evo.ShutdownWithContext(ctx)` also run the hooks first.

## Use it without evo

The package has no evo imports, so library code can use it directly:

```go
import "github.com/getevo/evo/v2/lib/shutdown"

shutdown.Register(func() {
    producer.Close()
})

// later, when you stop:
shutdown.Run()
```

## Who registers hooks for you

- The NATS connector drains its connection (waits for in-flight messages).
- The Kafka connector stops consumers and flushes and closes producers.
