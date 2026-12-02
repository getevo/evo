# Configuration and Settings

EVO reads settings from four places: environment variables, the database, a YAML file and command-line arguments. You read any of them with one call, `settings.Get`.

```go
import "github.com/getevo/evo/v2/lib/settings"

name := settings.Get("APP.NAME", "my-service").String()
port := settings.Get("APP.PORT", 8080).Int()
```

`evo.Setup()` loads all settings for you. You don't need to call `settings.Init()` yourself.

## Where settings come from

When the same key is set in more than one place, the later source wins:

1. Environment variables
2. Database settings (only when the database is enabled)
3. The YAML file
4. Command-line arguments

So a command-line argument beats the YAML file, and the YAML file beats an environment variable.

## Do I need a config.yml?

No. Your app starts without one. EVO then uses the built-in HTTP defaults, so the server listens on `0.0.0.0:8080`.

```go
package main

import "github.com/getevo/evo/v2"

func main() {
    if err := evo.Setup(); err != nil {
        panic(err)
    }
    evo.Get("/hello", func(r *evo.Request) any {
        return "hello"
    })
    if err := evo.Run(); err != nil {
        panic(err)
    }
}
```

Run it with no config file and open `http://localhost:8080/hello`.

The default file is `./config.yml`. Use `-c` to load another one:

```bash
./myapp -c /etc/myapp/config.yml
```

## The HTTP section

These are the HTTP defaults EVO uses when there's no `HTTP` section at all:

| Key | Default | What it does |
|---|---|---|
| `Host` | `0.0.0.0` | Address to listen on |
| `Port` | `8080` | Port to listen on |
| `Network` | `tcp4` | Not applied yet (see note below) |
| `Prefork` | `false` | Not applied yet (see note below) |
| `ServerHeader` | `EVO NG` | Value of the `Server` response header |
| `StrictRouting` | `false` | Treat `/foo` and `/foo/` as different routes |
| `CaseSensitive` | `false` | Treat `/Foo` and `/foo` as different routes |
| `Immutable` | `false` | Keep request values valid after the handler returns |
| `UnescapePath` | `false` | Decode `%xx` in the path before routing |
| `ETag` | `false` | Not applied yet (see note below) |
| `BodyLimit` | `128kb` | Largest request body the server accepts |
| `Concurrency` | `1024` | Most connections at the same time |
| `ReadTimeout` | `1s` | Time to read the full request |
| `WriteTimeout` | `5s` | Time to write the response |
| `IdleTimeout` | `0` | Keep-alive wait time. `0` means use `ReadTimeout` |
| `ReadBufferSize` | `8kb` | Read buffer per connection. It also limits header size |
| `WriteBufferSize` | `4kb` | Write buffer per connection |
| `CompressedFileSuffix` | `.evo.gz` | Not applied yet (see note below) |
| `ProxyHeader` | empty | Header that holds the client IP (see below) |
| `GETOnly` | `false` | Reject every method except GET |
| `DisableKeepalive` | `false` | Close the connection after each response |
| `DisableDefaultDate` | `false` | Don't send the `Date` header |
| `DisableDefaultContentType` | `false` | Don't send a default `Content-Type` |
| `DisableHeaderNormalizing` | `false` | Keep header names exactly as sent |
| `ReduceMemoryUsage` | `false` | Use less memory, more CPU |
| `EnablePrintRoutes` | `false` | Not applied yet (see note below) |
| `Recover` | `true` | Turn a panic in a handler into a `500` |

Here is the same thing as YAML. Copy it if you want to start from the defaults:

```yaml
HTTP:
  Host: 0.0.0.0
  Port: "8080"
  Network: tcp4
  Prefork: false
  ServerHeader: EVO NG
  StrictRouting: false
  CaseSensitive: false
  Immutable: false
  UnescapePath: false
  ETag: false
  BodyLimit: 128kb
  Concurrency: 1024
  ReadTimeout: 1s
  WriteTimeout: 5s
  IdleTimeout: 0
  ReadBufferSize: 8kb
  WriteBufferSize: 4kb
  CompressedFileSuffix: .evo.gz
  ProxyHeader: ""
  GETOnly: false
  DisableKeepalive: false
  DisableDefaultDate: false
  DisableDefaultContentType: false
  DisableHeaderNormalizing: false
  ReduceMemoryUsage: false
  EnablePrintRoutes: false
  Recover: true
```

EVO accepts `Network`, `Prefork`, `ETag`, `CompressedFileSuffix` and `EnablePrintRoutes`, but it doesn't pass them to the server yet. Fiber v3 moved these options, so changing them has no effect for now.

Key names don't care about case or underscores. `BodyLimit`, `bodylimit` and `body_limit` all work.

### Write the whole HTTP section

This part trips people up. The defaults above are used only when the `HTTP` section is missing. Once you write an `HTTP` section, every key you leave out stays empty. It does not fall back to the default.

```yaml
# Bad: Host, ReadTimeout, BodyLimit and the rest are now empty
HTTP:
  Port: "9090"
```

So when you write an `HTTP` section, copy the full block above and change what you need.

There's one exception. `Recover` stays on when you leave it out, so a short `HTTP` section never turns crash protection off by accident.

### Recover from panics

`Recover` is on by default. When a handler panics, EVO logs the panic with a stack trace and sends `500 Internal Server Error`. The server keeps running and serves the next request.

To turn it off, add this line to your `HTTP` section:

```yaml
  Recover: false
```

With `Recover: false`, a panic in a handler stops your app.

### Client IP and ProxyHeader

`Request.IP()` finds the client IP for you. It checks these in order and uses the first valid IP:

1. The header in `ProxyHeader`, if you set one
2. `CF-Connecting-IP`
3. `True-Client-IP`
4. `X-Real-IP`
5. `X-Forwarded-For` (the first IP in the list)
6. `X-Client-IP`
7. The remote address of the connection

`ProxyHeader` is empty by default, so most apps don't need to set it. Set it only when your proxy uses a header that isn't in the list:

```yaml
  ProxyHeader: X-My-Client-IP
```

`IP()` remembers which header worked and checks it first on the next requests. If that header is missing later, it searches again.

Clients can fake these headers. Only trust `IP()` when a proxy you control sets them.

### HTTP settings come from the YAML file

EVO builds the HTTP config from the `HTTP` section of the YAML file. An environment variable like `HTTP_PORT` or an argument like `--HTTP.Port 9090` doesn't change the server port.

## YAML files

A bigger example:

```yaml
# config.yml
Database:
  Enabled: true
  Type: postgres
  Server: "localhost:5432"
  Username: "postgres"
  Password: "secret"
  Database: "myapp"

App:
  Name: "MyApp"
  Debug: false
```

See [Database](database.md) for all database keys.

You read nested keys with dots:

```go
settings.Get("APP.NAME").String()      // "MyApp"
settings.Get("Database.Type").String() // "postgres"
```

## Key names

Every key is changed to upper case, and every character that isn't a letter or a digit becomes `_`:

```
database.host  ->  DATABASE_HOST
HTTP-Port      ->  HTTP_PORT
app/name       ->  APP_NAME
```

So all of these read the same value:

```go
settings.Get("database.host")
settings.Get("DATABASE_HOST")
settings.Get("Database-Host")
```

## Environment variables

Every environment variable is a setting:

```bash
export APP_NAME=MyService
```

```go
settings.Get("APP.NAME").String() // "MyService"
```

## Command-line arguments

Two forms work:

```bash
./myapp APP.NAME=MyService
./myapp --APP.NAME MyService
```

Both set `APP.NAME`. Note that `--APP.NAME=MyService` does not work. With `--`, put a space before the value.

## Reading values

`settings.Get` returns a `generic.Value`. Convert it to the type you need:

```go
v := settings.Get("MY.KEY", "default")

v.String()   // string
v.Int()      // int
v.Int64()    // int64
v.Float64()  // float64
v.Bool()     // bool
v.Duration() // time.Duration, from "30s", "5m", "1h"
v.Time()     // time.Time
v.IsNil()    // true when there is no value
```

The second argument is the default. You get it when the key isn't set.

Check if a key exists:

```go
if ok, v := settings.Has("FEATURE.ENABLED"); ok {
    fmt.Println("feature flag:", v.Bool())
}
```

Get a copy of everything:

```go
for key, value := range settings.All() {
    fmt.Println(key, "=", value)
}
```

## Changing values at runtime

```go
settings.Set("APP.MAINTENANCE", true)

settings.SetMulti(map[string]any{
    "APP.DEBUG":   false,
    "CACHE.TTL":   "5m",
})
```

When the database is enabled, `Set` and `SetMulti` also save the value to the database.

Save all settings to a file or to the database:

```go
settings.SaveToYAML("./config.yml")

if err := settings.SaveToDB(); err != nil {
    log.Error("failed to save settings", "error", err)
}
```

## Reloading

`settings.Reload()` reads every source again:

```go
if err := settings.Reload(); err != nil {
    log.Error("reload failed", "error", err)
}
```

`OnReload` runs your function after each reload:

```go
settings.OnReload(func() {
    log.Info("configuration reloaded")
})
```

The web server doesn't restart on reload. HTTP settings are read once, in `evo.Setup()`.

## Watching a key

`settings.Track` runs your function once right away, and again each time `Set` or `SetMulti` changes a matching key. `Reload` doesn't trigger it.

```go
settings.Track("OPENAI.API_KEY", func() {
    apiKey = settings.Get("OPENAI.API_KEY").String()
    client = openai.NewClient(apiKey)
})
```

The function gets no arguments. Read the new value inside it.

You can use `*` as a wildcard:

```go
settings.Track("DATABASE.*", func() {
    log.Info("database config changed")
})

settings.Track("*", func() {
    log.Info("some setting changed")
})
```

## Settings in the database

When the database is enabled, EVO also loads settings from the `settings` and `settings_domain` tables. EVO doesn't create these tables. If they don't exist, EVO skips this step without an error.

## Check required keys at startup

```go
for _, key := range []string{"DATABASE.SERVER", "DATABASE.USERNAME", "APP.SECRET"} {
    if ok, _ := settings.Has(key); !ok {
        log.Fatal("missing required config: " + key)
    }
}
```

## See also

- [Web Server](webserver.md)
- [Database](database.md)
- [Args](args.md)
- [Logging](log.md)
