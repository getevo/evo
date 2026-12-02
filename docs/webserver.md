# Web Server

EVO's web server is built on [Fiber v3](https://github.com/gofiber/fiber), which runs on [fasthttp](https://github.com/valyala/fasthttp). Each request reaches your code as an `*evo.Request`. It wraps the Fiber context and adds helpers for responses, settings and errors.

## Start a server

```go
package main

import "github.com/getevo/evo/v2"

func main() {
    if err := evo.Setup(); err != nil {
        panic(err)
    }

    evo.Get("/hello", func(r *evo.Request) any {
        return "hello world"
    })

    if err := evo.Run(); err != nil {
        panic(err)
    }
}
```

You don't need a `config.yml` for this. Without one, the server listens on `0.0.0.0:8080`. See [Configuration](#configuration) below.

## Routes

A handler takes the request and returns a value:

```go
type Handler func(request *evo.Request) any
```

```go
evo.Get(path, handlers...)
evo.Post(path, handlers...)
evo.Put(path, handlers...)
evo.Patch(path, handlers...)
evo.Delete(path, handlers...)
evo.Head(path, handlers...)
evo.Options(path, handlers...)
evo.Trace(path, handlers...)
evo.Connect(path, handlers...)
evo.All(path, handlers...) // every method
```

They all return `fiber.Router`, so you can chain things like `.Name("users.show")`.

If you pass more than one handler, EVO runs them in order. It stops at the first one that returns a non-nil value.

## What your handler returns

EVO turns the return value into a response. Most values are wrapped in a JSON envelope:

```go
evo.Get("/user", func(r *evo.Request) any {
    return User{Name: "Ana"}
})
// 200 {"success":true,"data":{"name":"Ana"}}
```

| You return | Response |
|---|---|
| a struct, map, slice or pointer | `{"success":true,"data":...}` |
| a string or a number | `{"success":true,"data":...}` |
| a nil pointer, like `(*User)(nil)` | `{"success":true,"data":null}` |
| an `error` | `400 {"success":false,"errors":["..."]}` |
| a `[]error` | `400` with every error in `errors` |
| a `[]byte` | the bytes as they are, no envelope |
| a `bool` | sets `success` to that value |
| an `outcome` response | exactly what you built, see [Outcome](outcome.md) |
| `nil` | nothing. EVO moves on to the next handler |

All integer types work, including `int16`, `int32` and `int64`.

You can also call `r.WriteResponse(...)` yourself with the same kinds of values.

## Errors

`r.Error` sends an error response right away and stops the handler chain:

```go
evo.Get("/users/:id", func(r *evo.Request) any {
    user, err := findUser(r.Param("id").Int())
    if r.Error(err, 404) {
        return nil
    }
    return user
})
// on error: 404 {"success":false,"errors":["user not found"]}
```

`r.Error` returns `false` when `err` is nil, so the handler keeps going. Without a code, the status is `400`.

Don't write `return r.Error(err)`. When `err` is nil, that returns `false`, and EVO sends `{"success":false}`.

To collect several errors before you answer, use `r.PushError` and `r.HasError`:

```go
if name == "" {
    r.PushError("name is required")
}
if age < 18 {
    r.PushError("age must be 18 or more", 422)
}
if r.HasError() {
    return false // sends {"success":false,"errors":[...]}
}
```

## Panics

If a handler panics, EVO logs the panic with a stack trace and sends `500 Internal Server Error`. The server keeps running.

```go
evo.Get("/boom", func(r *evo.Request) any {
    var m map[string]int
    m["x"] = 1 // panics: the client gets a 500, the app stays up
    return nil
})
```

This is on by default. To turn it off, set `Recover: false` in the `HTTP` section of your config. Then a panic stops the app.

## Middleware

```go
type Middleware func(request *evo.Request) error
```

```go
evo.Use("/api", func(r *evo.Request) error {
    if r.Header("Authorization") == "" {
        return r.SendStatus(401)
    }
    return r.Next()
})
```

Call `r.Next()` to pass the request on.

`evo.Any` handles every request that no route matched. Set it before `evo.Run()`:

```go
evo.Any = func(r *evo.Request) error {
    return r.SendStatus(404)
}
```

Without `evo.Any`, unmatched requests get `404`.

## Route groups

```go
api := evo.Group("/api/v1")
api.Get("/users", listUsers)
api.Post("/users", createUser)

// with middleware
admin := evo.Group("/admin", authMiddleware)
admin.Get("/dashboard", dashboard)

// nested
v2 := api.Group("/v2")
v2.Get("/users", listUsersV2)

// name prefix for the routes in the group
api.Name("api.")
```

## Route parameters

```go
evo.Get("/users/:id", func(r *evo.Request) any {
    return r.Param("id").Int()
})

evo.Get("/users/:userId/orders/:orderId", func(r *evo.Request) any {
    userID := r.Param("userId").Int64()
    orderID := r.Param("orderId").String()
    return map[string]any{"user": userID, "order": orderID}
})

// wildcard
evo.Get("/files/*", func(r *evo.Request) any {
    return r.Param("*").String()
})

// all params as a map
evo.Get("/a/:x/b/:y", func(r *evo.Request) any {
    return r.Params() // map[string]string{"x": "...", "y": "..."}
})
```

`r.OverrideParam("id", "42")` changes a param value. Use it in middleware, before the handler runs.

## Query string

```go
// GET /search?q=fiber&page=2&active=true
evo.Get("/search", func(r *evo.Request) any {
    q := r.Query("q").String()
    page := r.Query("page").Int()
    active := r.Query("active").Bool()
    all := r.Queries() // map[string]string
    return map[string]any{"q": q, "page": page, "active": active, "all": all}
})
```

## Request headers

```go
token := r.Header("Authorization")
if r.HasHeader("X-Request-ID") {
    // ...
}
all := r.ReqHeaders() // map[string]string
id := r.RequestID()
```

## Request body

### Bind to a struct

```go
type CreateUserDTO struct {
    Name  string `json:"name" form:"name"`
    Email string `json:"email" form:"email"`
    Age   int    `json:"age" form:"age"`
}

evo.Post("/users", func(r *evo.Request) any {
    var dto CreateUserDTO
    if err := r.Bind().Body(&dto); err != nil {
        return err
    }
    return dto
})
```

`Bind()` picks the decoder from the `Content-Type` header: JSON, XML, form or multipart. You can bind more than one source:

```go
err := r.Bind().Body(&body).Query(&q).Header(&h)
```

`r.BodyParser(&dto)` is the older way. It still works.

### Other ways to read the body

```go
raw := r.Body()     // string
b := r.BodyRaw()    // []byte, not decompressed
has := r.HasBody()  // bool

// read JSON without a struct (gjson)
name := r.ParseJsonBody().Get("user.name").String()

// one form field
email := r.FormValue("email").String()
```

### File upload

```go
evo.Post("/upload", func(r *evo.Request) any {
    file, err := r.FormFile("avatar")
    if err != nil {
        return err
    }
    if err := r.SaveFile(file, "./uploads/"+file.Filename); err != nil {
        return err
    }
    return "saved"
})
```

`r.SaveFileToStorage(file, path, storage)` saves to any `fiber.Storage` instead of the local disk.

## Client IP

```go
ip := r.IP()   // "203.0.113.5"
ips := r.IPs() // all IPs in X-Forwarded-For
```

`r.IP()` checks these in order and returns the first valid IP:

1. The header set in `HTTP.ProxyHeader`, if any
2. `CF-Connecting-IP`
3. `True-Client-IP`
4. `X-Real-IP`
5. `X-Forwarded-For` (the first IP in the list)
6. `X-Client-IP`
7. The remote address of the connection

A port after the IP is dropped. So it works behind Cloudflare, Nginx and most load balancers without any setup. `ProxyHeader` is empty by default.

`IP()` remembers the header that worked and checks it first next time. If that header is missing on a later request, it searches the list again.

Clients can send any of these headers themselves. Only trust `IP()` for security checks when a proxy you control sets the header.

## URL and connection info

```go
r.FullURL()     // https://example.com/info?x=1
r.BaseURL()     // https://example.com
r.Path()        // /info
r.OriginalURL() // /info?x=1
r.FullPath()    // the route pattern, like /users/:id
r.Hostname()    // example.com
r.Host()        // example.com:8080
r.Protocol()    // https
r.Port()        // 443
r.Method()      // GET
r.IsSecure()    // true on TLS
r.IsFromLocal() // true from localhost
r.XHR()         // true for X-Requested-With: XMLHttpRequest
r.Referer()     // the Referer header
r.IsWebSocket() // a WebSocket upgrade
r.IsPreflight() // a CORS preflight OPTIONS request
```

## Content-Type and Accept

```go
r.MediaType()   // "application/json"
r.Charset()     // "utf-8"
r.Is("json")    // true for application/json
r.IsJSON()
r.IsForm()
r.IsMultipart()

r.AcceptsJSON()
r.AcceptsHTML()
r.AcceptsXML()
r.AcceptsEventStream()
r.AcceptLanguage()                     // "en-US"
r.AcceptEncoding()                     // "gzip"
r.AcceptsLanguages("en", "fr", "de")   // best match or ""
r.AcceptsCharsets("utf-8", "iso-8859-1")
r.AcceptsEncodings("gzip", "deflate")
```

## Sending a response yourself

You don't have to return a value. You can write the response directly:

```go
r.JSON(user)                  // JSON, no envelope
r.XML(user)
r.SendString("hello")
r.SendHTML("<h1>hello</h1>")
r.AutoFormat(data)            // picks the format from the Accept header
r.SendStatus(204)
r.Status(201).JSON(created)
r.SendFile("./report.pdf")
r.Download("./report.pdf", "monthly-report.pdf")
r.MsgPack(data)
r.CBOR(data)
r.Write([]byte("raw bytes"))  // also takes a string, int, bool or io.Reader
r.Writef("Hello, %s!", name)
r.WriteString("more text")
r.Drop()                      // close the connection, send nothing
```

### Change the body before it's sent

`r.OnResponse` lets you change the body at the last moment. Your function gets the body and returns the new one:

```go
evo.Get("/report", func(r *evo.Request) any {
    r.OnResponse(func(body []byte) []byte {
        log.Info("response size", "bytes", len(body))
        return nil // keep the body
    })
    return report
})

evo.Get("/legacy", func(r *evo.Request) any {
    r.OnResponse(func(body []byte) []byte {
        return append([]byte("callback("), append(body, ')')...)
    })
    return data
})
// callback({"success":true,"data":...})
```

- The bytes you return become the body.
- Return `nil` to keep the body as it is.
- Return `[]byte{}` to send an empty body.

The hook runs for bodies EVO writes: returned values, `r.WriteResponse`, `r.JSON` and `r.Write`. It doesn't run for streams (`io.Reader`) or for Fiber senders like `r.SendString` and `r.SendFile`. Call it in the handler. A middleware gets its own `*Request`, so a hook set there doesn't reach the handler. If you call it twice, the second function replaces the first.

### Streaming

```go
evo.Get("/stream", func(r *evo.Request) any {
    return r.SendStreamWriter(func(w *bufio.Writer) {
        for i := 0; i < 5; i++ {
            fmt.Fprintf(w, "data: chunk %d\n\n", i)
            w.Flush()
        }
    })
})
```

`r.SendStream(reader)` sends any `io.Reader`.

For Server-Sent Events, set the headers first:

```go
r.Set("Content-Type", "text/event-stream")
r.Set("Cache-Control", "no-cache")
```

### Early hints

```go
r.SendEarlyHints([]string{"</style.css>; rel=preload; as=style"})
```

### Range requests

```go
rng, err := r.Range(fileSize)
if err != nil {
    return r.SendStatus(416)
}
// rng.Type is "bytes", rng.Ranges holds the start and end offsets
```

## Redirects

```go
r.Redirect("/new-path")      // 303 (Fiber's default)
r.Redirect("/new-path", 301)

// fixed redirects, set up once at startup
evo.Redirect("/old", "/new")          // 307
evo.Redirect("/old", "/new", 302)
evo.RedirectPermanent("/old", "/new") // 301
evo.RedirectTemporary("/old", "/new") // 302
```

With `outcome`, see [Outcome redirects](outcome.md#redirects).

## Response headers

```go
r.Set("X-Custom", "value")
r.SetHeader("X-Custom", "value") // same as Set
r.AppendHeader("Vary", "Accept-Encoding")
r.Type("json")                   // Content-Type from an extension
r.Vary("Accept-Language")
r.Attachment("report.pdf")       // Content-Disposition: attachment
r.SetCacheControl(time.Hour, "public")

ct := r.GetRespHeader("Content-Type")
all := r.RespHeaders()
```

## Cookies

```go
val := r.Cookie("session")

r.SetCookie("session", "abc123")
r.SetCookie("session", "abc123", 24*time.Hour)
r.SetCookie("prefs", map[string]any{"theme": "dark"}) // JSON, then base64

r.SetRawCookie(&outcome.Cookie{
    Name:     "session",
    Value:    "abc123",
    Path:     "/",
    Secure:   true,
    HTTPOnly: true,
    SameSite: "Strict",
    Expires:  time.Now().Add(24 * time.Hour),
})

r.ClearCookie("session")
```

## Per-request values

Store a value in middleware and read it in the handler:

```go
evo.Use("/", func(r *evo.Request) error {
    r.Locals("userID", 42)
    return r.Next()
})

evo.Get("/profile", func(r *evo.Request) any {
    return r.Var("userID").Int()
})
```

`r.SetContext(ctx)` replaces the request's `context.Context`, for example to add a deadline.

## Static files

```go
evo.Static("/", "./public")

evo.Static("/static", "./assets", static.Config{
    Browse:    false,
    Compress:  true,
    ByteRange: true,
    MaxAge:    3600,
})
```

## Named routes

```go
evo.Get("/users/:id", showUser).Name("users.show")

// in a handler
url := r.Route("users.show", "id", 42) // "/users/42"
```

## List routes

```go
for _, route := range evo.GetRoutes(true) { // true: skip middleware
    fmt.Println(route.Method, route.Path)
}
```

## Shutdown

`evo.Run()` stops cleanly on Ctrl+C or SIGTERM. It waits up to 5 seconds, then exits. Press Ctrl+C again to exit at once.

You can also stop the server from code:

```go
evo.Shutdown()
evo.ShutdownWithTimeout(30 * time.Second)
evo.ShutdownWithContext(ctx)
```

To run your own cleanup on shutdown, see [Shutdown hooks](../lib/shutdown/README.md).

## The Fiber app

```go
fiberApp := evo.GetFiber() // *fiber.App
```

## Configuration

The server reads the `HTTP` section of `config.yml`. With no `HTTP` section, these defaults are used:

| Key | Default |
|---|---|
| `Host` | `0.0.0.0` |
| `Port` | `8080` |
| `Network` | `tcp4` |
| `ServerHeader` | `EVO NG` |
| `BodyLimit` | `128kb` |
| `Concurrency` | `1024` |
| `ReadTimeout` | `1s` |
| `WriteTimeout` | `5s` |
| `IdleTimeout` | `0` |
| `ReadBufferSize` | `8kb` |
| `WriteBufferSize` | `4kb` |
| `ProxyHeader` | empty |
| `Recover` | `true` |
| everything else | `false` or empty |

If you write an `HTTP` section, keys you leave out stay empty. They don't take the defaults. `Recover` is the one exception: it stays on unless you set it to `false`.

The full list of keys, with a YAML block you can copy, is in [Configuration](configuration.md#the-http-section).
