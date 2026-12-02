# curl

`curl` is a small HTTP client on top of Go's `net/http`. One call sends the request, and you pass options in any order.

```go
import "github.com/getevo/evo/v2/lib/curl"

resp, err := curl.Get("https://api.ipify.org?format=json")
if err != nil {
    panic(err)
}
fmt.Println(resp.Status(), resp.String())
fmt.Println(resp.Dot("ip").String())
```

Send JSON with a token and retry on 502/503/504. Each try times out after 5 seconds:

```go
resp, err := curl.Post("https://api.example.com/orders",
    curl.BodyJSON(order),
    curl.BearerAuth{Token: token},
    curl.Retry(3),
    5*time.Second,
)
var out Result
err = resp.ToJSON(&out)
```

## Options at a glance

| Option | What it does |
|---|---|
| `curl.Header{...}`, `http.Header` | add headers |
| `curl.ReservedHeader{...}` | set headers, replacing old values |
| `curl.QueryParam{...}` | add to the query string |
| `curl.Param{...}`, `url.Values` | query string for GET/HEAD, form body for others |
| `curl.BodyJSON(v)`, `curl.BodyXML(v)`, `curl.BodyRaw(v)` | request body |
| `curl.BasicAuth{...}`, `curl.BearerAuth{...}` | `Authorization` header |
| `time.Duration`, `curl.Timeout` | timeout for this request |
| `curl.Retry(n)` | retry up to n times |
| `curl.Cache{Duration: d}` | cache GET/HEAD responses |
| `context.Context` | cancel the request |
| `*http.Client` | use your own client |
| `curl.File("./a.jpg")`, `curl.FileUpload{...}` | multipart upload (POST/PUT) |
| `curl.Debug` | print the request and response |
| `curl.OnResponse(fn)` | callback after the response |

## Recent behavior

- The cache key includes `Authorization`, `Proxy-Authorization` and `Cookie` (hashed). Two users never share a cached response.
- A cache hit gives back the status code and headers too, not only the body.
- A per-request timeout copies the client but keeps its connection pool.
- `curl.File()` returns an error if a file can't be opened, and the request fails with it.

## Watch out

`curl.Cache` uses the default [memo](../memo/README.md) driver. The default memory driver has no serializer, so the first cache write panics. Set one, or pass a Redis driver:

```go
memo.DefaultDriver().SetSerializer(serializer.JSON)

// or use Redis (connect it first, after evo.Setup())
memo.AddDriver(redis.Driver)
curl.Get(url, curl.Cache{Duration: time.Minute, Interface: redis.Driver})
```

## Full guide

All options with examples: [docs/curl.md](../../docs/curl.md).
