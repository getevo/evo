# json

`json` gives you two column types for GORM, `JSON` and `JSONMap`, plus helpers to query and update JSON columns in SQL.
It also has a few small helpers to read JSON fast with a path like `"user.name"`.

```go
import "github.com/getevo/evo/v2/lib/json"

type Product struct {
    ID    uint
    Attrs json.JSON    // any JSON value
    Meta  json.JSONMap // a JSON object as map[string]any
}

p := Product{
    Attrs: json.Parse(map[string]any{"color": "red", "size": 42}),
    Meta:  json.JSONMap{"source": "import"},
}
db.Create(&p)

fmt.Println(p.Attrs.Get("color").String()) // red
fmt.Println(p.Meta.Get("source").String()) // import
```

The column type is `JSON` on MySQL and SQLite, and `JSONB` on Postgres. On MySQL (not MariaDB) values are written with `CAST(? AS JSON)`.

Looking for a typed column like `JSONType[MyStruct]`? That lives in [`lib/db/types`](../db/types).

## The JSON type

`JSON` is raw JSON bytes. It keeps the value as it is.

```go
j := json.Parse(v)            // marshal v, ignore the error
j, err := json.TryParse(v)    // marshal v, return the error
j, err := json.Marshal(v)     // same as TryParse

var out MyStruct
err = j.Unmarshal(&out)       // decode into a struct

j.Get("items.0.name")         // read one value (gjson path)
j.Array()                     // top-level array as []gjson.Result
j.ForEach(func(k, v gjson.Result) bool { return true })
j.String()
```

`Get`, `Array` and `ForEach` use [gjson](https://github.com/tidwall/gjson) path syntax.

An empty `JSON` is saved as `NULL`. A `NULL` from the database is read as `JSON("null")`.

## The JSONMap type

`JSONMap` is `map[string]any`. Use it when the column always holds an object.

```go
m := json.JSONMap{"a": 1}
m["b"] = "two"
m.Get("a").Int()
```

A `NULL` from the database becomes an empty map. Numbers come back as a string-backed number type, not `float64`, so big integers don't lose precision.

## Unmarshal from many inputs

`json.Unmarshal` takes a `string`, `[]byte`, `JSON`, `JSONMap`, `io.Reader` or `io.ReadCloser` (it closes it for you).

```go
var user User
err := json.Unmarshal(resp.Body, &user)
```

## Query JSON columns

These build SQL for `Where`. They work on MySQL, SQLite and Postgres unless noted.

```go
// attrs has the key color
db.Where(json.JSONQuery("attrs").HasKey("color")).Find(&products)

// attrs.color = "red"
db.Where(json.JSONQuery("attrs").Equals("red", "color")).Find(&products)

// nested: attrs.size.width = 10
db.Where(json.JSONQuery("attrs").Equals(10, "size", "width")).Find(&products)

// MySQL only: the tags array contains "sale"
db.Where(json.JSONArrayQuery("tags").Contains("sale")).Find(&products)

// MySQL only: JSON_OVERLAPS
db.Where(json.JSONOverlaps(json.Column("tags"), `["a","b"]`)).Find(&products)
```

`JSONArrayQuery` and `JSONOverlaps` write no SQL at all on SQLite or Postgres. You end up with `SELECT ... WHERE` and nothing after it, and the database returns a syntax error. Only use them on MySQL.

## Update fields inside a JSON column

```go
// MySQL / SQLite: path is "color", "size.width", "tags[0]"
db.Model(&p).UpdateColumn("attrs", json.JSONSet("attrs").Set("color", "blue"))

// Postgres: path is "{color}", "{size,width}"
db.Model(&p).UpdateColumn("attrs", json.JSONSet("attrs").Set("{color}", "blue"))
```

You can chain `.Set()` to change several fields in one update.
