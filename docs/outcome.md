# Outcome: HTTP Responses

`lib/outcome` helps you build an HTTP response in one line. You pick a status, add data, and chain extra things like headers or cookies. Then you return it from your handler.

```go
import "github.com/getevo/evo/v2/lib/outcome"
```

## A first example

```go
evo.Get("/users/:id", func(r *evo.Request) any {
    user, err := getUserByID(r.Param("id").String())
    if err != nil {
        return outcome.NotFound("user not found")
    }
    return outcome.OK(user)
})
```

`outcome.OK(user)` sends `200` with the user as JSON. `outcome.NotFound(...)` sends `404` with the text you gave.

Outcome sends your data as it is. It doesn't wrap it in EVO's `{"success":...,"data":...}` envelope. If you want the envelope, return the plain value instead (see [Web Server](webserver.md)).

## How the body is built

Every constructor takes one optional value. The type of that value decides the body:

| You pass | Body | Content-Type |
|---|---|---|
| nothing | the status text, like `"OK"` or `"Not Found"` | `text/plain` |
| a `string` | the string | `text/plain` |
| a `[]byte` | the bytes | `application/octet-stream` |
| a struct, map, slice or array | JSON | `application/json` |
| anything else (a number, a bool) | the value printed as text | `text/plain` |

```go
return outcome.OK()                                  // 200, body "OK"
return outcome.OK("done")                            // 200, body "done"
return outcome.OK(map[string]any{"id": 1})           // 200, body {"id":1}
return outcome.Created(newUser)                      // 201, user as JSON
return outcome.NoContent()                           // 204, empty body
```

## All constructors

Success:

| Function | Status |
|---|---|
| `OK(data...)` | 200 |
| `Created(data...)` | 201 |
| `Accepted(data...)` | 202 |
| `NoContent(data...)` | 204 |

Client errors:

| Function | Status |
|---|---|
| `BadRequest(data...)` | 400 |
| `Unauthorized(data...)` | 401 |
| `Forbidden(data...)` | 403 |
| `NotFound(data...)` | 404 |
| `NotAcceptable(data...)` | 406 |
| `RequestTimeout(data...)` | 408 |
| `Conflict(data...)` | 409 |
| `UnprocessableEntity(data...)` | 422 |
| `TooManyRequests(data...)` | 429 |
| `UnavailableForLegalReasons(data...)` | 451 |

Server errors:

| Function | Status |
|---|---|
| `InternalServerError(data...)` | 500 |
| `ServiceUnavailable(data...)` | 503 |
| `GatewayTimeout(data...)` | 504 |

`UnAuthorized` and `StatusOk` still work, but they're old names. Use `Unauthorized` and `OK`.

## Text, HTML and JSON

```go
return outcome.Text("plain text")      // 200, text/plain
return outcome.Html("<h1>Hello</h1>")  // 200, text/html
return outcome.Json(myStruct)          // 200, application/json
```

If `Json` can't encode your value, you get a `500` with the error text.

## Redirects

```go
return outcome.Redirect("/new-path")                // 307
return outcome.Redirect("/login", 302)              // your own code
return outcome.RedirectTemporary("/new-path")       // 307
return outcome.RedirectPermanent("/canonical")      // 308
```

Headers and cookies you add to a redirect are sent too:

```go
return outcome.Redirect("/login").
    Header("X-Reason", "session-expired").
    Cookie("session", "", time.Now().Add(-time.Hour)) // clear the cookie
```

If you build the response by hand and leave the status empty, EVO uses `307`:

```go
return &outcome.Response{RedirectURL: "/next"} // 307, Location: /next
```

## Chain methods

Every constructor returns `*outcome.Response`. You can chain these methods on it.

### Status

```go
return outcome.OK(data).Status(206)
```

### Header

```go
return outcome.OK(data).
    Header("X-Request-ID", requestID).
    Header("X-API-Version", "v2")
```

### Content

Replaces the body. Strings and `[]byte` go out as they are. Numbers and bools are printed as text. Anything else becomes JSON.

```go
return outcome.OK().Content(myStruct)
```

### Cookie

```go
return outcome.OK(data).Cookie("session", token)                  // no expiry
return outcome.OK(data).Cookie("session", token, 24*time.Hour)    // expires in 24h
return outcome.OK(data).Cookie("session", token, expiresAt)       // a time.Time
return outcome.OK(data).Cookie("prefs", prefs, 30*24*time.Hour)   // struct or map: JSON, then base64
```

The cookie path is `/`.

### RawCookie

Use it when you need every cookie field:

```go
return outcome.OK(data).RawCookie(outcome.Cookie{
    Name:     "session",
    Value:    token,
    Path:     "/",
    Secure:   true,
    HTTPOnly: true,
    SameSite: "Strict",
    Expires:  time.Now().Add(24 * time.Hour),
})
```

### Error

Adds an error message and sets the status. With no code, the status is `400`.

```go
return new(outcome.Response).Error("email is taken", 409) // 409, body "email is taken"
return new(outcome.Response).Error("bad input")           // 400
```

The code you pass is the code the client gets. EVO only falls back to `400` when the response has errors and no status at all.

The error text becomes the body only when the body is still empty. So `outcome.OK().Error("x", 422)` sends `422` with the body `"OK"`. Start from `new(outcome.Response)` if you want the message as the body.

### SetCacheControl

```go
return outcome.OK(data).SetCacheControl(time.Hour)                          // max-age=3600
return outcome.OK(data).SetCacheControl(5*time.Minute, "public", "must-revalidate")
return outcome.OK(data).SetCacheControl(0, "no-store")
```

### Filename

Tells the browser to download the body as a file:

```go
return outcome.OK(pdfBytes).
    Header("Content-Type", "application/pdf").
    Filename("report.pdf")
```

The name is made safe for the header. Quotes are escaped and control characters are removed. Names with non-ASCII letters work too. For example, the name `"r\u00e9sum\u00e9.pdf"` (the word resume with accents on both e letters) is sent as:

```
Content-Disposition: attachment; filename*=utf-8''r%C3%A9sum%C3%A9.pdf
```

### ShowInBrowser

Asks the browser to show the file instead of saving it:

```go
return outcome.OK(imageBytes).
    Header("Content-Type", "image/png").
    ShowInBrowser()
```

## Full handler examples

### Create a record

```go
evo.Post("/api/users", func(r *evo.Request) any {
    var input CreateUserInput
    if err := r.BodyParser(&input); err != nil {
        return outcome.BadRequest("invalid request body")
    }
    if errs := validation.Struct(input); len(errs) > 0 {
        return outcome.UnprocessableEntity(errs)
    }
    user, err := createUser(input)
    if err != nil {
        return outcome.InternalServerError(err.Error())
    }
    return outcome.Created(user).
        Header("Location", "/api/users/"+strconv.Itoa(user.ID))
})
```

### Log in

```go
evo.Post("/auth/login", func(r *evo.Request) any {
    email := r.FormValue("email").String()
    password := r.FormValue("password").String()
    token, err := authenticate(email, password)
    if err != nil {
        return outcome.Unauthorized("invalid credentials")
    }
    return outcome.OK(map[string]string{"token": token}).
        Cookie("session", token, 24*time.Hour)
})
```

### Download a file

```go
evo.Get("/reports/:id/pdf", func(r *evo.Request) any {
    id := r.Param("id").String()
    data, err := generatePDF(id)
    if err != nil {
        return outcome.NotFound("report not found")
    }
    return outcome.OK(data).
        Header("Content-Type", "application/pdf").
        Filename("report-" + id + ".pdf").
        SetCacheControl(10 * time.Minute)
})
```

### A page of results

```go
evo.Get("/api/articles", func(r *evo.Request) any {
    page := r.Query("page").Int()
    if page < 1 {
        page = 1
    }
    limit := 20

    var articles []Article
    var total int64
    db.Model(&Article{}).Count(&total)
    db.Offset((page - 1) * limit).Limit(limit).Find(&articles)

    return outcome.OK(map[string]any{
        "data":  articles,
        "total": total,
        "page":  page,
    })
})
```

## Your own response types

Give your type a `GetResponse() outcome.Response` method. Then you can return it from a handler.

```go
type APIResult struct {
    Success bool   `json:"success"`
    Message string `json:"message,omitempty"`
}

func (a APIResult) GetResponse() outcome.Response {
    code := 200
    if !a.Success {
        code = 400
    }
    return outcome.Response{StatusCode: code, Data: a}
}

evo.Get("/api/ping", func(r *evo.Request) any {
    return APIResult{Success: true, Message: "pong"}
})
```

You don't need to call `json.Marshal`. When `Data` is a struct or a map, EVO sends it as JSON. If `ContentType` is empty, the header is `application/json`.

## The Response struct

```go
type Response struct {
    ContentType string
    Data        interface{}       // []byte, string, io.Reader, or a value to send as JSON
    StatusCode  int
    Headers     map[string]string
    RedirectURL string
    Cookies     []*Cookie
    Errors      []string
}
```

If `Data` is an `io.Reader`, EVO streams it.

`GetData()` gives you the body as bytes:

```go
resp := outcome.OK(myData)
body := resp.GetData() // []byte
```

## The Cookie struct

```go
type Cookie struct {
    Name     string
    Value    string
    Path     string
    Domain   string
    Expires  time.Time
    Secure   bool
    HTTPOnly bool
    SameSite string // "Strict", "Lax" or "None"
}
```

## See also

- [Web Server](webserver.md)
- [Validation](validation.md)
- [Errors](../lib/errors/README.md)
