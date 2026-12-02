# CURL

`curl` is a simple HTTP client on top of Go's `net/http`. You make a request with one call and pass options in any order. The library finds each option by its type.

```go
import "github.com/getevo/evo/v2/lib/curl"

resp, err := curl.Get("https://api.ipify.org?format=json")
if err != nil {
    panic(err)
}
fmt.Println(resp.String())
```

## Contents

- [Methods](#methods)
- [Read the response](#read-the-response)
- [Headers](#headers)
- [Query string and form values](#query-string-and-form-values)
- [Request body](#request-body)
- [Auth](#auth)
- [Timeout](#timeout)
- [Retry](#retry)
- [Cache](#cache)
- [Context](#context)
- [Custom HTTP client](#custom-http-client)
- [Upload files](#upload-files)
- [Download with progress](#download-with-progress)
- [OnResponse callbacks](#onresponse-callbacks)
- [Debug](#debug)
- [Request cost](#request-cost)
- [Global settings](#global-settings)
- [Low level access](#low-level-access)

---

## Methods

```go
curl.Get(url, options...)
curl.Post(url, options...)
curl.Put(url, options...)
curl.Patch(url, options...)
curl.Delete(url, options...)
curl.Head(url, options...)
curl.Options(url, options...)
curl.Do("PURGE", url, options...) // any method
```

Each one returns `(*curl.Resp, error)`. You get an `error` when the request can't be sent (bad URL, no connection, timeout). A 404 or 500 is not an error. Check `resp.Status()` for that.

You can also make your own client with its own settings:

```go
c := curl.New()
c.SetTimeout(10 * time.Second)
resp, err := c.Get(url)
```

---

## Read the response

```go
resp, err := curl.Get("https://api.ipify.org?format=json")

resp.Status()               // 200
resp.Header("Content-Type") // one response header
resp.String()               // body as string
resp.Bytes()                // body as []byte
s, err := resp.ToString()   // same, with the read error
b, err := resp.ToBytes()
resp.Dot("ip").String()     // read one JSON field (gjson path)
```

Decode the body into a struct:

```go
var result struct {
    IP string `json:"ip"`
}
err = resp.ToJSON(&result) // or resp.ToXML(&result)
```

Save or stream the body:

```go
err = resp.ToFile("./out.json")
err = resp.ToWriter(os.Stdout)
```

---

## Headers

`curl.Header` adds headers. `http.Header` works too.

```go
resp, err := curl.Get(url, curl.Header{
    "X-Request-Id": "abc-123",
})
```

`curl.ReservedHeader` sets a header and replaces any old value:

```go
resp, err := curl.Post(url, curl.ReservedHeader{
    "User-Agent":   "my-app/1.0",
    "Content-Type": "text/plain",
})
```

Build headers from a struct. Fields become header names, using their `json` tags:

```go
type Meta struct {
    Client string `json:"X-Client"`
}
resp, err := curl.Get(url, curl.HeaderFromStruct(Meta{Client: "web"}))
```

Set the `Host` header with `curl.Host("example.com")`. Add cookies with `*http.Cookie`, `http.Cookie`, `[]*http.Cookie` or `[]http.Cookie`.

---

## Query string and form values

`curl.QueryParam` always goes into the URL:

```go
resp, err := curl.Get("https://postman-echo.com/get", curl.QueryParam{
    "q":    "hello world",
    "page": 2,
})
```

`curl.Param` (and `url.Values`) goes into the URL for GET and HEAD. For other methods it is sent as a form body (`application/x-www-form-urlencoded`):

```go
resp, err := curl.Post("https://postman-echo.com/post", curl.Param{
    "name": "Alice",
    "age":  30,
})
```

---

## Request body

JSON. The `Content-Type` is set for you:

```go
data := struct {
    Name string
    Age  int
}{"Alice", 30}

resp, err := curl.Post("https://postman-echo.com/post", curl.BodyJSON(data))
```

XML:

```go
resp, err := curl.Post(url, curl.BodyXML(data))
```

Raw body. `curl.BodyRaw` takes a `string`, `[]byte` or `io.Reader`:

```go
resp, err := curl.Post(url, curl.BodyRaw("hello world!"))
```

You can also pass a `string`, `[]byte`, `bytes.Buffer` or any `io.Reader` directly.

---

## Auth

```go
resp, err := curl.Get(url, curl.BasicAuth{Username: "user", Password: "pass"})
resp, err := curl.Get(url, curl.BearerAuth{Token: "eyJhbGci..."})
```

---

## Timeout

The default client has a 2 minute timeout. Pass a `time.Duration` (or `curl.Timeout`) to change it for one request:

```go
resp, err := curl.Get("https://example.com/slow", 3*time.Second)
```

The library copies the client for this request, so the shared client is not changed. The copy keeps the same connection pool, so connections are still reused.

---

## Retry

`curl.Retry(n)` tries again up to `n` times when the connection fails or the server returns 502, 503 or 504. It waits 1s, then 2s, then 4s, and so on.

```go
resp, err := curl.Get(url, curl.Retry(3))
```

A timeout (`5*time.Second`) applies to each try, not to the whole call. `Retry(3)` with a 5 second timeout can take about 27 seconds in the worst case. To limit the whole call, use a `context.Context` with a deadline.

A body you passed as a string, `[]byte`, `BodyJSON`, `BodyXML` or form values is sent again on each try. A body from an `io.Reader` (this includes `BodyRaw`) can only be read once, so don't use Retry with it. If you pass a `context.Context` and it is cancelled while waiting, the call stops and returns the context error.

---

## Cache

`curl.Cache` keeps a response in a [memo](../lib/memo/README.md) cache for a while. The next same request gets the stored copy and doesn't go to the network.

```go
resp, err := curl.Get("https://api.example.com/rates", curl.Cache{Duration: 10 * time.Minute})
```

Things to know:

- Only GET and HEAD requests are cached. On other methods the option is ignored.
- The cache key is built from the method, the full URL, and the `Authorization`, `Proxy-Authorization` and `Cookie` headers. These are hashed, so secrets are not stored in plain text, and two users never get each other's response.
- A cache hit gives you the status code, the headers and the body. `resp.Status()`, `resp.Header()` and `resp.Dump()` all work.
- By default it uses `memo.DefaultDriver()`. If no driver is set, nothing is cached. To use a different driver, set `Interface`:

```go
memo.AddDriver(redis.Driver) // connects; do this after evo.Setup()
resp, err := curl.Get(url, curl.Cache{Duration: time.Minute, Interface: redis.Driver})
```

Careful: the default memory driver in memo has no serializer, so the first cache write panics. Use Redis, or set a serializer after `evo.Setup()`:

```go
memo.DefaultDriver().SetSerializer(serializer.JSON)
```

---

## Context

Pass a `context.Context` to cancel the request or set a deadline:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

resp, err := curl.Get(url, ctx)
```

---

## Custom HTTP client

Pass an `*http.Client` to use it for one request:

```go
client := &http.Client{
    Timeout: 10 * time.Second,
    Transport: &http.Transport{
        MaxIdleConns:        10,
        IdleConnTimeout:     30 * time.Second,
        TLSHandshakeTimeout: 5 * time.Second,
    },
}
resp, err := curl.Get(url, client)
```

To change the client for all requests, use `curl.SetClient(client)`.

---

## Upload files

`curl.File` takes one or more file paths (glob patterns work) and uploads them as a multipart form. Each file gets the field name `media`.

```go
resp, err := curl.Post("https://postman-echo.com/post", curl.File("./photos/*.jpg"))
```

If no file matches, or a file can't be opened, the call returns an error and nothing is sent.

For your own field names, use `curl.FileUpload`:

```go
f, err := os.Open("./test.jpg")
if err != nil {
    panic(err)
}
resp, err := curl.Post("https://postman-echo.com/post",
    curl.FileUpload{FieldName: "image", FileName: "test.jpg", File: f},
    curl.Param{"title": "My photo"}, // sent as extra form fields
)
```

The library closes the files when it's done. Uploads only work with POST and PUT.

Show upload progress:

```go
var progress curl.UploadProgress = func(current, total int64) {
    fmt.Printf("%d of %d bytes\n", current, total)
}
resp, err := curl.Post(url, curl.File("./big.zip"), progress)
```

---

## Download with progress

```go
var progress curl.DownloadProgress = func(current, total int64) {
    fmt.Printf("%.1f%%\n", float64(current)/float64(total)*100)
}

resp, err := curl.Get("https://example.com/file.bin", progress)
if err != nil {
    panic(err)
}
err = resp.ToFile("./file.bin")
```

Progress is reported every 200ms while `ToFile` writes the file. Change it with `curl.SetProgressInterval(time.Second)`. It only works when the server sends a `Content-Length`.

---

## OnResponse callbacks

Run a function after a response arrives. Handy for logging or metrics.

For one request:

```go
resp, err := curl.Get(url, curl.OnResponse(func(r *curl.Resp) {
    log.Info("http call", "url", r.Request().URL.String(), "status", r.Status())
}))
```

For every request:

```go
curl.SetOnResponse(func(r *curl.Resp) {
    metrics.Count("http_out", r.Status())
})
```

Callbacks don't run on a cache hit.

---

## Debug

Print the request and response of one call:

```go
resp, err := curl.Get(url, curl.Debug)
```

Or print it yourself:

```go
fmt.Println(resp.Dump())
```

Choose what `Dump` shows with flags:

```go
curl.SetFlags(curl.LreqHead | curl.LrespHead | curl.LrespBody)
```

Flags: `LreqHead`, `LreqBody`, `LrespHead`, `LrespBody`, `Lcost`, and `LstdFlags` (the first four, the default).

---

## Request cost

`resp.Cost()` tells you how long the request took. It is only measured when the `Lcost` flag is on:

```go
curl.SetFlags(curl.LstdFlags | curl.Lcost)

resp, err := curl.Get(url)
fmt.Println(resp.Cost().Milliseconds(), "ms")
```

---

## Global settings

These change the shared default client:

```go
curl.SetTimeout(30 * time.Second)
curl.EnableInsecureTLS(true)   // skip TLS checks (testing only)
curl.EnableCookie(false)       // turn the cookie jar off
curl.SetProxyUrl("http://proxy:8080")
curl.SetJSONEscapeHTML(false)
curl.SetJSONIndent("", "  ")
curl.SetXMLIndent("", "  ")
curl.SetProgressInterval(time.Second)
curl.SetClient(myClient)
```

---

## Low level access

```go
var req *http.Request = resp.Request()
var res *http.Response = resp.Response()
```

---

#### [< Table of Contents](https://github.com/getevo/evo#table-of-contents)
