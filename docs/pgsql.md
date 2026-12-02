# PostgreSQL Driver

`lib/pgsql` connects EVO to PostgreSQL through GORM.
It plugs into EVO's [migration](migration.md), and it supports pgvector columns for embeddings.

```go
package main

import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/pgsql"
)

func main() {
    if err := evo.Setup(pgsql.Driver{}); err != nil {
        panic(err)
    }
    evo.Run()
}
```

```yaml
Database:
  Enabled: true
  Type: postgres               # postgres, postgresql or pgsql
  Server: "localhost:5432"
  Username: "postgres"
  Password: "secret"
  Database: "myapp"
  Schema: "public"
  SSLMode: "disable"
  Debug: 3
```

## Configuration

The driver builds this DSN:

```
host=<host> port=<port> user=<Username> password=<Password> dbname=<Database> sslmode=<mode> <Params>
```

- `Server` is `host:port`. Without a port, it uses `5432`.
- `SSLMode`: `true`, `require` or `1` means `sslmode=require`. Anything else means `sslmode=disable`.
- `Params` goes at the end as you wrote it, as `key=value` pairs split by spaces. For example `connect_timeout=5`.

For the other keys (`Debug`, `SlowQueryThreshold`, ...) see [Database](database.md#configuration).

### Schema

`Schema` (default `public`) tells the migrator where to look for your tables. The `CREATE` and `ALTER` statements don't name a schema, so Postgres puts new tables in the first schema of the connection's `search_path`.

So keep the two the same. If you use a schema other than `public`, create it, and set it as the user's search path:

```sql
CREATE SCHEMA tenant_a;
ALTER ROLE app_user SET search_path = tenant_a;
```

```yaml
Database:
  Schema: "tenant_a"
```

If they differ, the migrator looks in one schema while the tables live in another. Every run then thinks the tables are missing.

## Migration

The full guide is in [Database Migration](migration.md). Here is a Postgres example:

```go
type Invoice struct {
    ID        uint      `gorm:"column:id;primaryKey;autoIncrement"`
    UserID    uint      `gorm:"column:user_id;fk:users"`
    Number    string    `gorm:"column:number;size:30;uniqueIndex"`
    Total     float64   `gorm:"column:total;precision:12;scale:2;default:0"`
    Rate      float64   `gorm:"column:rate;type:double precision"`
    Status    string    `gorm:"column:status;type:enum('open','paid');default:open"`
    Note      string    `gorm:"column:note;type:text;fulltext;comment:free text from the customer"`
    IssuedAt  time.Time `gorm:"column:issued_at;type:timestamp with time zone"`
    UpdatedAt time.Time `gorm:"column:updated_at;on_update:CURRENT_TIMESTAMP"`
}

func (App) Register() error {
    db.UseModel(Invoice{}, User{})
    return nil
}
```

```shell
./myapp --migration-dry-run   # print the SQL
./myapp --migration-do        # run it
```

What you get:

- `id` is `BIGSERIAL`.
- `user_id` gets a foreign key to `users.id` with `ON DELETE CASCADE ON UPDATE CASCADE`.
- `number` gets a unique index.
- `total` is `numeric(12,2)`. `rate` is `double precision`, and `issued_at` is `timestamp with time zone`.
- `status` uses a new enum type named `invoices_status_enum`.
- `note` gets a GIN full-text index named `ft_invoices` and a column comment.
- `updated_at` gets a trigger that sets it to `CURRENT_TIMESTAMP` on every update.
- The table comment is set to `0.0.0`. EVO keeps the table version there.

### Postgres details

- Auto increment columns become `SERIAL` or `BIGSERIAL`.
- `unsigned` doesn't exist in Postgres. `type:int unsigned` becomes `int`.
- Long type names are shortened: `character varying(100)` becomes `varchar(100)`, `timestamp with time zone` becomes `timestamptz`.
- Enum: EVO creates the type `<table>_<column>_enum`. When you add a value to the tag, EVO adds it to the type. It never removes values. The dry run always shows some `DO $$ ... $$` lines for enum columns. They are safe to run again.
- Full text: all `fulltext` columns share one GIN index, `ft_<table>`, built on `to_tsvector('english', ...)`. A tag like `index:ft_body,class:FULLTEXT` makes a separate GIN index.
- Unique: the `unique` tag makes an index named `idx_unique_<table>_<column>`.
- `on_update`: EVO creates a function `update_<table>_<column>_column()` and a trigger `set_<column>_<table>`. The trigger sets the column to `CURRENT_TIMESTAMP` on every update, whatever value you send.
- `charset` and `collate` tags are ignored, and so are the table engine and charset methods.
- A new `NOT NULL` column on a table with rows gets a zero value first (`''`, `0`, `false` or `'{}'`), then the default is removed again.
- Some type changes get a `USING` clause, for example `varchar` to `int` or `boolean`.
- Indexes not in the model are dropped, but not those whose name starts with `fk_`, and not expression indexes you made by hand.

### Migration lock

EVO takes `pg_advisory_lock(hashtext('schema_migration_lock'))` before it migrates. A second copy of your app waits until the first one is done.

The lock belongs to one database connection. If the app crashes, Postgres closes that connection and frees the lock. You can't free it from another connection with `pg_advisory_unlock`. If you think it's stuck, look for the session that holds it:

```sql
SELECT pid, state, query FROM pg_stat_activity
WHERE pid IN (SELECT pid FROM pg_locks WHERE locktype = 'advisory');
```

## Vector columns (pgvector)

`types.Vector` stores an embedding in a pgvector `vector` column, with an HNSW or IVFFlat index:

```go
import "github.com/getevo/evo/v2/lib/db/types"

type Document struct {
    ID        uint         `gorm:"column:id;primaryKey;autoIncrement"`
    Body      string       `gorm:"column:body;type:text"`
    Embedding types.Vector `gorm:"column:embedding;size:1536;vector_index:hnsw"`
}

var docs []Document
db.Model(&Document{}).
    Scopes(types.Nearest("embedding", query, types.VectorCosine)).
    Limit(5).
    Find(&docs)
```

The migration runs `CREATE EXTENSION IF NOT EXISTS vector`, then adds the `vector(1536)` column and the index. The column can be `NULL`, because a row usually exists before its embedding.

This needs Postgres with pgvector installed. The other drivers have no vector type. The full guide is in [Vector Columns](vector.md).

## Using the database

```go
import "github.com/getevo/evo/v2/lib/db"

inv := Invoice{Number: "2026-0001", Total: 99.50}
db.Create(&inv)

var open []Invoice
db.Where("status = ?", "open").Find(&open)

// Full-text search. It uses the ft_invoices index.
var found []Invoice
db.Where("to_tsvector('english', note) @@ plainto_tsquery('english', ?)", "refund").Find(&found)
```

JSON types make a `json` column. Add `type:jsonb` if you want `jsonb`:

```go
type Product struct {
    ID   uint                     `gorm:"column:id;primaryKey;autoIncrement"`
    Meta types.JSON               `gorm:"column:meta;type:jsonb"`
    Tags types.JSONSlice[string]  `gorm:"column:tags;type:jsonb"`
}
```

More in [Database](database.md).

## Use the dialect without evo.Setup

```go
import (
    "fmt"

    evopg "github.com/getevo/evo/v2/lib/pgsql"
    "github.com/getevo/evo/v2/lib/db/schema"
    "gorm.io/driver/postgres"
    "gorm.io/gorm"
)

func main() {
    evopg.RegisterDialect() // uses the "public" schema

    gdb, err := gorm.Open(postgres.Open("host=localhost user=postgres password=secret dbname=myapp sslmode=disable"), &gorm.Config{})
    if err != nil {
        panic(err)
    }

    schema.UseModel(gdb, Invoice{})
    for _, q := range schema.GetMigrationScript(gdb) {
        fmt.Println(q)
    }
}
```

For another schema, use `schema.SetDialect(evopg.NewPGDialect("tenant_a"))` instead of `RegisterDialect()`.

## Common problems

**Can't connect.**
Check `Server`, `Username`, `Password` and `Database`. Many local servers need `SSLMode: disable`.

**Every run wants to create my tables again.**
`Schema` and the connection's `search_path` don't match. See [Schema](#schema).

**`permission denied to create extension "vector"`**
Your user can't create extensions. Ask an admin to run `CREATE EXTENSION vector;` once. After that, EVO's `IF NOT EXISTS` does nothing.

**I removed a value from an enum tag, but it's still in the type.**
EVO only adds enum values. Remove it by hand if you must.

**The migration waits forever.**
Another copy of your app holds the migration lock. Wait for it, or find it with the query in [Migration lock](#migration-lock).

## See also

- [Database](database.md)
- [Database Migration](migration.md)
- [Vector Columns (pgvector)](vector.md)
- [MySQL Driver](mysql.md)
- [SQLite Driver](sqlite.md)
- [Health Checks](health-checks.md)
