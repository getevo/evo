# SQLite Driver

`lib/sqlite` connects EVO to a SQLite file, or to a database in memory.
It's pure Go (it uses `github.com/glebarez/sqlite`), so you don't need cgo or a C compiler.
It's good for tests, small tools and local development.

```go
package main

import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/sqlite"
)

func main() {
    if err := evo.Setup(sqlite.Driver{}); err != nil {
        panic(err)
    }
    evo.Run()
}
```

```yaml
Database:
  Enabled: true
  Type: sqlite
  Server: "./data/app.db"   # file path. Leave empty for an in-memory database.
```

## Configuration

SQLite reads only two settings besides `Enabled` and `Type`:

| Key | What it does |
|---|---|
| `Server` | The file path, or a SQLite DSN. Empty means `:memory:`. |
| `Debug` | Log level: 4 = all queries, 3 = warnings, 2 = errors, anything else = silent. |

`Username`, `Password`, `Database`, `Params` and `SSLMode` are not used.

When it opens the database, the driver also:

- turns on foreign key checks on every connection (`_pragma=foreign_keys(1)` is added to the DSN, unless you set it yourself),
- sets `PRAGMA journal_mode = WAL`.

## In-memory databases

```yaml
Database:
  Enabled: true
  Type: sqlite
  Server: ""            # or ":memory:"
```

Each new connection to a private in-memory database opens a new, empty database. So the driver keeps the pool at one connection. All your queries then see the same data.

This has one catch. Inside a transaction, use `tx`, never the outer `db`:

```go
err := db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Create(&user).Error; err != nil {
        return err
    }
    // Wrong: db.Create(&order). It waits for the one connection,
    // which tx is holding, so the app hangs.
    return tx.Create(&order).Error // right
})
```

If you want several connections to share one in-memory database, use a shared cache DSN. The pool is then not limited:

```yaml
Server: "file::memory:?cache=shared"
```

## Migration

Migration works the same way as on other databases. See [Database Migration](migration.md).

```go
type Note struct {
    ID        uint      `gorm:"column:id;primaryKey;autoIncrement"`
    Title     string    `gorm:"column:title;size:200;index"`
    Body      string    `gorm:"column:body;type:text"`
    Done      bool      `gorm:"column:done;default:false"`
    CreatedAt time.Time `gorm:"column:created_at"`
}

func (App) Register() error {
    db.UseModel(Note{})
    return db.DoMigration()
}
```

SQLite gives this table:

```sql
CREATE TABLE IF NOT EXISTS "notes"(
	"id" integer NOT NULL PRIMARY KEY AUTOINCREMENT,
	"title" text NOT NULL,
	"body" text NOT NULL,
	"done" numeric DEFAULT '0' NOT NULL,
	"created_at" datetime DEFAULT CURRENT_TIMESTAMP NOT NULL
);
CREATE INDEX "idx_notes_title" ON "notes" ("title");
```

### What SQLite can and can't do

SQLite has a small `ALTER TABLE`, so the migrator does less here:

| Change | What happens |
|---|---|
| New table | Created. |
| New column | Added. A `NOT NULL` column gets a fixed default so old rows have a value: `''`, `0`, `0.0`, or `'0001-01-01 00:00:00'` for times. |
| Changed type, default or null rule | Not changed. The dry run shows a `--` comment about it. |
| New, changed or removed index | Created, rebuilt or dropped. |
| Column removed from the model | Kept. With `--strict` you only get a comment. |
| `fk` tag | No foreign key is created. The dry run shows a `-- SQLite FK: ...` comment. |
| `fulltext` tag | Ignored. |
| `index:...,class:FULLTEXT` | Becomes a plain index. |
| `on_update`, `comment`, `charset`, `collate` | Ignored. |

Types are mapped to SQLite's own types: anything with `int` becomes `integer`, text types become `text`, `float`/`double` become `real`, `decimal`/`numeric`/`bool` become `numeric`, and dates and times become `datetime`. So `type:unsigned big int` gives `integer`.

If you need to change a column or add a foreign key, make a new table by hand, copy the data, and swap the tables.

### Other details

- There is no migration lock on SQLite.
- Versions of [versioned migrations](migration.md#versioned-migrations) are kept in a table named `_schema_meta`.
- Migration history is kept in `schema_migration`, the same as on other databases.

## Common problems

**My data is gone after a restart.**
You're using an in-memory database. Set `Server` to a file path.

**The app hangs inside `db.Transaction`.**
You used `db` inside the callback on an in-memory database. Use `tx`.

**I changed a column type, but SQLite still has the old one.**
SQLite can't change columns. Run `--migration-dry-run` to see the comment, then change the table by hand.

**My foreign keys are missing.**
EVO doesn't create them on SQLite. Create the table by hand with `REFERENCES` if you need them.

## See also

- [Database](database.md)
- [Database Migration](migration.md)
- [MySQL Driver](mysql.md)
- [PostgreSQL Driver](pgsql.md)
