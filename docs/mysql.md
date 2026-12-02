# MySQL Driver

`lib/mysql` connects EVO to MySQL or MariaDB through GORM.
It finds out by itself if the server is MariaDB, and it plugs into EVO's [migration](migration.md).

```go
package main

import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/mysql"
)

func main() {
    if err := evo.Setup(mysql.Driver{}); err != nil {
        panic(err)
    }
    evo.Run()
}
```

```yaml
Database:
  Enabled: true
  Type: mysql                  # mysql or mariadb
  Server: "127.0.0.1:3306"
  Username: "root"
  Password: "secret"
  Database: "myapp"
  Params: "charset=utf8mb4&parseTime=True&loc=Local"
  Debug: 3
```

## Configuration

The driver builds this DSN:

```
<Username>:<Password>@tcp(<Server>)/<Database>?<Params>
```

`Params` goes in as you wrote it. This is a good start:

```
charset=utf8mb4&parseTime=True&loc=Local
```

- `charset=utf8mb4` stores all of Unicode, emoji too.
- `parseTime=True` reads `DATETIME` and `TIMESTAMP` into `time.Time`. Without it, scanning a time field fails.
- `loc=Local` uses your server's time zone.

For the other keys (`Debug`, `SlowQueryThreshold`, ...) see [Database](database.md#configuration).

### TiDB

TiDB speaks the MySQL protocol, so you use this same driver and point `Server` at TiDB:

```yaml
Database:
  Type: mysql
  Server: "tidb-host:4000"
```

## MariaDB

When it connects, the driver runs `SELECT VERSION()`. If the answer contains `mariadb`, EVO switches a few things:

`json` columns become `longtext`, because MariaDB has no real JSON type. `types.JSON` still works the same in Go. You don't need to set anything.

## Migration

The full guide is in [Database Migration](migration.md). Here is a MySQL example:

```go
type Article struct {
    ID        uint       `gorm:"column:id;primaryKey;autoIncrement"`
    UserID    uint       `gorm:"column:user_id;fk:users"`
    Title     string     `gorm:"column:title;size:200;fulltext"`
    Body      string     `gorm:"column:body;type:text;fulltext"`
    Status    string     `gorm:"column:status;type:enum('draft','live');default:draft"`
    Views     uint32     `gorm:"column:views"`
    Price     float64    `gorm:"column:price;precision:10;scale:2;default:0"`
    Code      string     `gorm:"column:code;size:20;charset:latin1;collate:latin1_bin;comment:short code"`
    CreatedAt time.Time  `gorm:"column:created_at"`
    UpdatedAt time.Time  `gorm:"column:updated_at;on_update:CURRENT_TIMESTAMP"`
    DeletedAt *time.Time `gorm:"column:deleted_at"`
}

func (App) Register() error {
    db.UseModel(Article{}, User{})
    return nil
}
```

```shell
./myapp --migration-dry-run   # print the SQL
./myapp --migration-do        # run it
```

What you get:

- `id` is `bigint unsigned AUTO_INCREMENT`, and `views` is `int unsigned`.
- `user_id` gets a foreign key to `users.id` with `ON DELETE CASCADE ON UPDATE CASCADE`. It's also `bigint unsigned`, to match `users.id`.
- `title` and `body` share one `FULLTEXT` index, named `title`.
- `status` is a real `enum('draft','live')` with the default `draft`.
- `price` is `decimal(10,2)`.
- `code` has its own charset, collation and comment.
- `created_at` is `timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP`.
- `updated_at` also gets `ON UPDATE CURRENT_TIMESTAMP`.
- `deleted_at` is a `timestamp` that can be `NULL`.
- The table uses `utf8mb4`, `utf8mb4_unicode_ci` and `INNODB`.

### Table engine, charset and collation

```go
func (Article) TableEngine() string    { return "InnoDB" }
func (Article) TableCharset() string   { return "utf8mb4" }
func (Article) TableCollation() string { return "utf8mb4_bin" }
```

Or change them for all tables:

```go
db.SetDefaultEngine("InnoDB")
db.SetDefaultCharset("utf8mb4")
db.SetDefaultCollation("utf8mb4_bin")
```

If a table's engine differs from the model, the migration changes it. If its charset or collation differs, the migration changes the table's default charset and collation. Columns that already exist keep theirs, unless they have their own `charset` or `collate` tag.

### Signed and unsigned

- `uint`, `uint32` and the other unsigned Go types make `unsigned` columns. You can also write it: `type:int unsigned`, `type:mediumint unsigned`.
- EVO never changes the sign of a column that already exists. Older EVO versions made `uint` fields signed. Those columns stay signed, and you won't see a change for them on every run.
- A foreign key column takes the sign of the column it points to. MySQL refuses a foreign key between a signed and an unsigned column (error 3780).

### How changes are applied

- New column: `ALTER TABLE ... ADD ... AFTER <previous column>`.
- Changed type, size, default, null rule, comment, charset, collation or position: `ALTER TABLE ... MODIFY COLUMN`.
- Changed primary key: `DROP PRIMARY KEY`, then `ADD PRIMARY KEY`.
- Changed index: `DROP INDEX`, then `CREATE INDEX`.
- An index in the database but not in the model is dropped, unless its name starts with `fk_`.
- `bigint(20)` and `bigint` count as the same type, and so do `0` and `0.00` as defaults. MySQL 8 and MariaDB report these in different ways.

### Migration lock

EVO takes `GET_LOCK('schema_migration_lock', 120)` before it migrates. If another copy of your app holds it for more than 120 seconds, the migration fails with "failed to acquire migration lock". If an app crashes, its connection closes and MySQL frees the lock.

## Using the database

```go
import "github.com/getevo/evo/v2/lib/db"

article := Article{Title: "Hello", Body: "First post"}
db.Create(&article)

var live []Article
db.Where("status = ?", "live").Order("created_at DESC").Find(&live)

db.Model(&article).Update("status", "live")

// Full-text search on the shared FULLTEXT index
var found []Article
db.Where("MATCH(title, body) AGAINST (?)", "hello").Find(&found)
```

More in [Database](database.md).

## Use the dialect without evo.Setup

In a test or a small script you can open GORM yourself and still use EVO's migrator:

```go
import (
    "fmt"

    evomysql "github.com/getevo/evo/v2/lib/mysql"
    "github.com/getevo/evo/v2/lib/db/schema"
    "gorm.io/driver/mysql"
    "gorm.io/gorm"
)

func main() {
    evomysql.RegisterDialect()

    dsn := "root:secret@tcp(127.0.0.1:3306)/myapp?parseTime=True"
    gdb, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
    if err != nil {
        panic(err)
    }

    schema.UseModel(gdb, Article{})
    for _, q := range schema.GetMigrationScript(gdb) {
        fmt.Println(q)
    }
    // or: schema.DoMigration(gdb)
}
```

## Common problems

**`Error 1049: Unknown database`**
The database doesn't exist. EVO creates tables, not databases. Run `CREATE DATABASE myapp;` first.

**`unsupported Scan, storing driver.Value type []uint8 into type *time.Time`**
Add `parseTime=True` to `Params`.

**Emoji turn into `????`**
Add `charset=utf8mb4` to `Params`, and use `utf8mb4` tables (the default).

**MySQL error 3780: columns are incompatible in a foreign key.**
One side is signed and the other unsigned. Recent EVO versions match the foreign key column to its target. If the target was made by hand, give both the same sign.

**JSON is stored as text on MariaDB.**
That's how MariaDB works. `types.JSON` handles it for you.

**Slow queries show up in the log.**
Queries slower than `SlowQueryThreshold` (default 500ms) are logged. Raise it, or fix the query.

## See also

- [Database](database.md)
- [Database Migration](migration.md)
- [PostgreSQL Driver](pgsql.md)
- [SQLite Driver](sqlite.md)
- [Health Checks](health-checks.md)
