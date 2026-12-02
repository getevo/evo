# Database

EVO gives you one database layer on top of [GORM](https://gorm.io/docs). You pick a driver, fill in `config.yml`, and use the `db` package anywhere in your app.
EVO can also create and update your tables from your structs. See [Database Migration](migration.md).

```go
package main

import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/db"
    "github.com/getevo/evo/v2/lib/mysql"
)

type User struct {
    ID   uint   `gorm:"column:id;primaryKey;autoIncrement"`
    Name string `gorm:"column:name;size:100"`
}

func main() {
    if err := evo.Setup(mysql.Driver{}); err != nil {
        panic(err)
    }
    db.UseModel(User{})
    if err := db.DoMigration(); err != nil { // creates the users table
        panic(err)
    }

    db.Create(&User{Name: "Alice"})

    var users []User
    db.Where("name = ?", "Alice").Find(&users)

    evo.Run()
}
```

## Drivers

| Database | Package | Driver | `Type` in config |
|---|---|---|---|
| MySQL | `lib/mysql` | `mysql.Driver{}` | `mysql` |
| MariaDB | `lib/mysql` | `mysql.Driver{}` | `mysql` or `mariadb` |
| TiDB | `lib/mysql` | `mysql.Driver{}` | `mysql` |
| PostgreSQL | `lib/pgsql` | `pgsql.Driver{}` | `postgres`, `postgresql` or `pgsql` |
| SQLite | `lib/sqlite` | `sqlite.Driver{}` | `sqlite` |

Pass exactly one driver to `evo.Setup()`. If `Database.Enabled` is `true` and you pass no driver, `Setup` returns an error. It also returns an error if `Type` names a different database than the driver you passed.

Each driver has its own page: [MySQL](mysql.md), [PostgreSQL](pgsql.md), [SQLite](sqlite.md).

## Configuration

### MySQL / MariaDB

```yaml
Database:
  Enabled: true
  Type: mysql
  Server: "127.0.0.1:3306"
  Username: "root"
  Password: "secret"
  Database: "myapp"
  Params: "charset=utf8mb4&parseTime=True&loc=Local"
  Debug: 3
  SlowQueryThreshold: "500ms"
```

### PostgreSQL

```yaml
Database:
  Enabled: true
  Type: postgres
  Server: "localhost:5432"
  Username: "postgres"
  Password: "secret"
  Database: "myapp"
  Schema: "public"
  SSLMode: "disable"
  Debug: 3
  SlowQueryThreshold: "500ms"
```

### SQLite

```yaml
Database:
  Enabled: true
  Type: sqlite
  Server: "./data/app.db"    # empty means in memory
```

### All keys

| Key | What it does |
|---|---|
| `Enabled` | Turns the database on. |
| `Type` | Which database. Must match the driver you pass to `evo.Setup()`. |
| `Server` | `host:port`. For SQLite, the file path. |
| `Username` | Database user. |
| `Password` | Database password. |
| `Database` | Database name. |
| `Schema` | Postgres only. The schema the migrator reads (default `public`). See [pgsql.md](pgsql.md#schema). |
| `SSLMode` | Postgres only. `true`, `require` or `1` turns TLS on. |
| `Params` | Extra DSN options, added as you wrote them. |
| `Debug` | GORM log level: `4` = every query, `3` = warnings, `2` = errors, anything else = silent. |
| `SlowQueryThreshold` | Queries slower than this (for example `500ms`) are logged. |
| `MaxOpenConns` | Most open connections in the pool. Also `max-open-connections`. |
| `MaxIdleConns` | Most idle connections kept in the pool. Also `max-idle-connections`. |
| `ConnMaxLifTime` | Close a connection after this long, for example `1h`. Also `connection-max-lifetime`. |
| `Cache` | Read, but not used. It has no effect. |

A key you leave out stays empty, as before. So a section without `Debug` logs nothing, and SQLite without a `Server` stays in memory.

EVO applies the three pool settings right after it opens the connection, but only the ones you set. A missing key, `0` or less leaves Go's own default (no limit on open connections, 2 idle, no lifetime). An in-memory SQLite database is skipped: it must stay at one connection, and a max lifetime would drop its data.

## Getting the connection

Most of the time you call the `db` package. It wraps the GORM functions you know:

```go
import "github.com/getevo/evo/v2/lib/db"

var user User
db.First(&user, 1)
```

If you need the `*gorm.DB` itself:

```go
gdb := db.GetInstance()   // the shared *gorm.DB
gdb = evo.GetDBO()        // the same, opens it if needed
gdb = evo.GetDBO(ctx)     // with a context
```

With a timeout:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

var user User
db.WithContext(ctx).First(&user, 1)
```

## Create, read, update, delete

### Create

```go
user := User{Name: "Alice"}
if err := db.Create(&user).Error; err != nil {
    return err
}
fmt.Println(user.ID) // set after the insert
```

### Read

```go
var user User
db.First(&user, 1)                      // by primary key

var users []User
db.Where("name LIKE ?", "A%").
    Order("id DESC").
    Limit(10).
    Find(&users)

var total int64
db.Model(&User{}).Where("name <> ?", "").Count(&total)
```

### Update

```go
db.Model(&user).Update("name", "Alice Smith")

db.Model(&user).Updates(User{Name: "Alice Smith"})   // skips zero values

db.Model(&user).Updates(map[string]any{"name": ""})  // a map also writes zero values
```

### Delete

```go
db.Delete(&user)
db.Where("id > ?", 100).Delete(&User{})
```

If the model has a soft delete field, `Delete` sets it instead of removing the row.

## Transactions

```go
err := db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Create(&order).Error; err != nil {
        return err // rolls back
    }
    if err := tx.Model(&product).Update("stock", gorm.Expr("stock - ?", 1)).Error; err != nil {
        return err
    }
    return nil // commits
})
```

Inside the callback, use `tx` for every query. On an in-memory SQLite database, calling `db` there makes your app hang. See [sqlite.md](sqlite.md#in-memory-databases).

By hand:

```go
tx := db.Begin()
if err := tx.Create(&record).Error; err != nil {
    tx.Rollback()
    return err
}
return tx.Commit().Error
```

## Raw SQL

```go
db.Exec("UPDATE users SET name = ? WHERE id = ?", "Bob", 7)

type Row struct {
    Name  string
    Count int64
}
var rows []Row
db.Raw("SELECT name, COUNT(*) AS count FROM users GROUP BY name").Scan(&rows)
```

## Models

`db.UseModel` registers models for migration and for lookups by name:

```go
db.UseModel(User{}, Order{})

all := db.Models()            // []schema.Model
m := db.GetModel("users")     // by table name, or by "package.Type"
fmt.Println(m.Table, m.PrimaryKey)
```

`evo.Models()` and `evo.GetModel()` do the same thing.

Pass values (`User{}`), not pointers. A pointer still migrates, but `GetModel` can't find it.

## Migration

```shell
./myapp --migration-dry-run   # show the SQL
./myapp --migration-do        # run it
```

```go
db.OnBeforeMigration(func(tx *gorm.DB) { log.Info("migrating") })
db.OnAfterMigration(func(tx *gorm.DB) { log.Info("done") })
```

The full guide, with all struct tags, is in [Database Migration](migration.md).

## Health checks

```go
import (
    "context"
    "time"

    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/db"
)

evo.OnHealthCheck(func() error {
    return db.Ping(context.Background(), db.GetInstance())
})

evo.OnReadyCheck(func() error {
    return db.WaitForDB(context.Background(), db.GetInstance(), 5, time.Second)
})
```

Other helpers:

```go
res := db.HealthCheck(ctx, db.GetInstance())
// res.Healthy, res.ResponseTime, res.ConnectionsOpen, res.ConnectionsInUse,
// res.ConnectionsIdle, res.MaxOpenConns, res.Error

stats, err := db.GetConnectionStats(db.GetInstance()) // sql.DBStats

err = db.CloseConnection(db.GetInstance())             // on shutdown
```

More in [Health Checks](health-checks.md).

## Small helpers

```go
db.IsEnabled()            // true once a connection is registered
db.DialectName()          // "mysql", "postgres" or "sqlite"
db.QuoteIdent("users")    // `users` on MySQL, "users" on Postgres and SQLite

sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
    return tx.Where("name = ?", "Alice").Find(&[]User{})
}) // the SQL, without running it
```

## Write your own driver

A driver is anything that has these three methods:

```go
type Driver interface {
    Name() string
    Open(config db.DriverConfig, gormConfig *gorm.Config) (*gorm.DB, error)
    GetMigrationScript(db *gorm.DB) []string
}
```

`Open` gets the config as a `db.DriverConfig` (`Server`, `Username`, `Password`, `Database`, `Schema`, `SSLMode`, `Params`). For migration, your driver also needs a `schema.Dialect`, registered with `schema.RegisterDialect(name, dialect)`. The built-in drivers in `lib/mysql`, `lib/pgsql` and `lib/sqlite` are good examples.

## See also

- [Database Migration](migration.md)
- [MySQL Driver](mysql.md)
- [PostgreSQL Driver](pgsql.md)
- [SQLite Driver](sqlite.md)
- [Vector Columns (pgvector)](vector.md)
- [Health Checks](health-checks.md)
- [GORM documentation](https://gorm.io/docs)
