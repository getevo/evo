# Database Migration

EVO reads your Go structs and makes the database match them. It creates missing tables, adds missing columns, fixes types and indexes, and adds foreign keys.
It works with MySQL, MariaDB, PostgreSQL and SQLite.
It only runs when you ask it to, with a flag or a function call.

```go
type User struct {
    ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
    Email string `gorm:"column:email;size:255;uniqueIndex"`
    Name  string `gorm:"column:name;size:100"`
}

func (App) Register() error {
    db.UseModel(User{})
    return nil
}
```

```shell
./myapp --migration-do
```

That's it. The `users` table now exists, with an `id`, an `email` with a unique index, and a `name`.

## Before you start

Changing a column can lose data. Making a `varchar(255)` into a `varchar(50)` cuts long values. Changing a charset can break text.
So back up your database, and look at the SQL with `--migration-dry-run` before you run it for real.

## Register your models

Call `db.UseModel` with every model you want in the database. Do it in your app's `Register()`, after `evo.Setup()` has opened the connection.

```go
import "github.com/getevo/evo/v2/lib/db"

func (App) Register() error {
    db.UseModel(User{}, Order{}, Product{})
    return nil
}
```

Pass values (`User{}`), not pointers (`&User{}`). A pointer still migrates, but then `db.GetModel("users")` can't find it.

The table name comes from GORM: `User` becomes `users`. Add a `TableName()` method to pick your own:

```go
func (User) TableName() string { return "app_user" }
```

## Run the migration

### With command line flags

`evo.Run()` checks these flags:

| Flag | What it does |
|---|---|
| `--migration-do` | Runs the migration, logs any error, then starts the server as usual. |
| `--migration-dry-run` | Prints the SQL it would run, then exits. Changes nothing. |
| `--migration-dump` | Prints the full `CREATE TABLE` script for all models, as if the database were empty, then exits. |
| `--migration-force` | Use with `--migration-do`. Runs the migration even if the schema hash says nothing changed. |
| `--strict` | Also drops columns that are in the database but not in your model (MySQL and Postgres). Be careful: this deletes data. |

```shell
./myapp --migration-dry-run              # look first
./myapp --migration-do                   # then apply
./myapp --migration-dump > schema.sql    # full schema for a new database
```

The migration runs inside `evo.Run()`, after every app's `Register()`, `Router()` and `WhenReady()`. If your `WhenReady()` needs the tables, migrate yourself in `Register()` (see below).

### From code

```go
import "github.com/getevo/evo/v2/lib/db"

func (App) Register() error {
    db.UseModel(Document{})
    if err := db.DoMigration(); err != nil {
        return err
    }
    return nil
}
```

Other helpers in the `db` package:

```go
queries := db.GetMigrationScript() // the SQL, as a []string, nothing runs
db.DryRunMigration()               // prints the SQL, returns it too
db.DumpSchema()                    // prints the full CREATE script, returns it too
```

There is also an older `evo.DoMigration()`. It runs the SQL with no lock, no hash check and no history. Use `db.DoMigration()`.

### Hooks

```go
db.OnBeforeMigration(func(tx *gorm.DB) { log.Info("migration starting") })
db.OnAfterMigration(func(tx *gorm.DB) { log.Info("migration done") })
```

These run only when there is SQL to run. On a boot where nothing changed, they don't run. So don't put seed data that must always exist here.

## What `db.DoMigration()` does

1. Creates the `schema_migration` history table if it's missing.
2. Takes the migration lock, so two copies of your app don't migrate at the same time.
3. Computes the schema hash of your models. If a successful run with the same hash is already in `schema_migration`, it stops here.
4. Reads the real database, compares it with your models, and builds the SQL.
5. Runs the SQL, then the versioned migrations, then the foreign keys.
6. Writes a row to `schema_migration` with the hash and `success` or `failed`.
7. Releases the lock.

### The schema hash

The hash is built from your models only: tables, columns, types, sizes, defaults, null rules, indexes, foreign key tags, comments, charset, collation, engine and the list of versioned migrations. If none of that changed, the run takes a few milliseconds and does nothing.

Two things follow from that:

- If someone changes the database by hand, the hash doesn't notice. Run with `--migration-force` to compare again.
- A run that failed is saved as `failed`, so the next boot tries again.

The history table looks like this (MySQL shown):

```sql
CREATE TABLE IF NOT EXISTS `schema_migration` (
  `id` BIGINT AUTO_INCREMENT PRIMARY KEY,
  `hash` CHAR(32) NOT NULL,
  `status` ENUM('success','failed') NOT NULL,
  `executed_queries` INT NOT NULL DEFAULT 0,
  `error_message` TEXT,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;
```

### The migration lock

| Database | Lock | If another app holds it |
|---|---|---|
| MySQL / MariaDB | `GET_LOCK('schema_migration_lock', 120)` | Waits up to 120 seconds, then returns an error. |
| PostgreSQL | `pg_advisory_lock(hashtext('schema_migration_lock'))` | Waits until it's free. |
| SQLite | none | No lock. |

The lock lives on one database connection. If your app crashes, the connection closes and the database frees the lock by itself.

## Struct tags

You write normal GORM tags. These are the ones the migrator reads.

| Tag | Example | MySQL / MariaDB | Postgres | SQLite |
|---|---|---|---|---|
| `column` | `column:email` | yes | yes | yes |
| `type` | `type:text`, `type:int unsigned` | yes | yes | mapped to a SQLite type |
| `size` | `size:100` | yes | yes | no effect |
| `precision`, `scale` | `precision:12;scale:2` | yes | yes | no effect |
| `primaryKey` | `primaryKey` | yes | yes | yes |
| `autoIncrement` | `autoIncrement` | yes | yes (`SERIAL` / `BIGSERIAL`) | yes |
| `default` | `default:new` | yes | yes | yes |
| `not null` | `not null` | yes | yes | yes |
| `nullable` | `nullable` | yes | yes | yes |
| `unique` | `unique` | yes | yes | yes |
| `index`, `uniqueIndex` | `index:idx_name` | yes | yes | yes |
| `index ... class:FULLTEXT` | `index:ft_body,class:FULLTEXT` | `FULLTEXT` index | GIN index | plain index |
| `fulltext` | `fulltext` | yes | yes (GIN) | ignored |
| `fk` | `fk:users` | yes | yes | not created |
| `fk_on_delete`, `fk_on_update` | `fk_on_delete:SET NULL` | yes | yes | not created |
| `on_update` | `on_update:CURRENT_TIMESTAMP` | yes | yes (trigger) | ignored |
| `comment` | `comment:short code` | yes | yes | ignored |
| `charset`, `collate` | `charset:latin1;collate:latin1_bin` | yes | ignored | ignored |
| `-:migration` | `-:migration` | skip this field | skip | skip |

The sections below show each one.

### Column name

```go
Email string `gorm:"column:email"`
```

Without `column`, GORM uses the field name in snake case: `CreatedAt` becomes `created_at`.

### Type and size

Without a `type` tag, EVO picks a type from the Go type:

| Go type | MySQL | Postgres | SQLite |
|---|---|---|---|
| `string` | `varchar(255)` (*) | `varchar(255)` | `text` |
| `string` + `size:100` | `varchar(100)` | `varchar(100)` | `text` |
| `int` | `bigint` | `bigint` | `integer` |
| `uint` | `bigint unsigned` | `bigint` | `integer` |
| `uint32` | `int unsigned` | `bigint` | `integer` |
| `bool` | `tinyint(1)` | `boolean` | `numeric` |
| `float64` | `double` | `numeric` | `real` |
| `float64` + `precision:10;scale:2` | `decimal(10,2)` | `numeric(10,2)` | `real` |
| `time.Time` | `timestamp` | `timestamptz` | `datetime` |

(*) On MySQL, a `string` with no `size` that has an index, a default or is a primary key becomes `varchar(191)`. Set `size` to be sure.

Use `type` for anything else:

```go
Bio     string  `gorm:"column:bio;type:text"`
Rank    uint16  `gorm:"column:rank;type:mediumint unsigned"`              // MySQL
Ratio   float64 `gorm:"column:ratio;type:double precision"`              // Postgres
At      time.Time `gorm:"column:at;type:timestamp with time zone"`      // Postgres
Status  string  `gorm:"column:status;type:enum('new','old');default:new"`
```

Types with more than one word are kept whole. On MySQL, `enum` is a real enum. On Postgres, EVO creates a type named `<table>_<column>_enum` and adds new values to it later. It never removes values. On SQLite an enum is plain `text`.

### Precision and scale

```go
Balance float64 `gorm:"column:balance;precision:12;scale:2;default:0"`
```

This gives `decimal(12,2)`: 12 digits in total, 2 of them after the dot. So the largest value is 9999999999.99.

### NULL and NOT NULL

A pointer field is nullable. A normal field is `NOT NULL`.

```go
DeletedAt *time.Time `gorm:"column:deleted_at"`          // NULL, DEFAULT NULL
Nick      string     `gorm:"column:nick;nullable"`        // NULL, even though it's not a pointer
Code      *string    `gorm:"column:code;not null"`        // NOT NULL, even though it's a pointer
```

A `time.Time` that is `NOT NULL` and has no default gets `DEFAULT CURRENT_TIMESTAMP`.

### Default

```go
Status string `gorm:"column:status;size:20;default:new"`
Level  int8   `gorm:"column:level;default:1"`
Active bool   `gorm:"column:active;default:true"`
```

You don't need quotes around a text default. `default:true` and `default:false` become `1` and `0` on MySQL and SQLite.

### Primary key and auto increment

```go
ID uint `gorm:"column:id;primaryKey;autoIncrement"`
```

For a key over several columns, put `primaryKey` on each one.

### Indexes

```go
type Post struct {
    ID       uint   `gorm:"column:id;primaryKey;autoIncrement"`
    Slug     string `gorm:"column:slug;size:100;index"`                // name picked by GORM
    Author   string `gorm:"column:author;size:50;index:idx_author"`    // your own name
    Year     int    `gorm:"column:year;index:idx_year_month"`          // two columns,
    Month    int    `gorm:"column:month;index:idx_year_month"`         // one index
    Email    string `gorm:"column:email;size:255;uniqueIndex"`         // unique
    TenantID uint   `gorm:"column:tenant_id;uniqueIndex:idx_tenant_code"`
    Code     string `gorm:"column:code;size:20;uniqueIndex:idx_tenant_code"`
    Phone    string `gorm:"column:phone;size:20;unique"`               // unique, auto name
}
```

- `unique` makes an index called `idx_unique_<column>` on MySQL, and `idx_unique_<table>_<column>` on Postgres and SQLite.
- For a unique index over several columns, use `uniqueIndex:name` on each column.
- EVO uses the index name, its columns and its class. Other GORM index options (`sort`, `where`, `length`) don't change the SQL.
- Names longer than 64 characters (63 on Postgres) are cut and get a short hash at the end.

Warning: an index that is in the database but not in your model gets dropped on the next migration. Indexes whose name starts with `fk_` are kept. If you add an index by hand, add it to the model too.

### Full-text search

There are two ways.

```go
type Article struct {
    ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
    Title string `gorm:"column:title;size:200;fulltext"`
    Body  string `gorm:"column:body;type:text;fulltext"`
    Tags  string `gorm:"column:tags;size:100;index:ft_tags,class:FULLTEXT"`
}
```

All columns with the `fulltext` tag share one index. On MySQL it's a `FULLTEXT` index named after the first column (`title` here). On Postgres it's a GIN index named `ft_<table>` over `to_tsvector('english', ...)`.

`index:name,class:FULLTEXT` gives you a separate, named full-text index. SQLite has no full-text index here: the `fulltext` tag is ignored, and `class:FULLTEXT` becomes a plain index.

### Foreign keys

```go
type Order struct {
    ID     uint `gorm:"column:id;primaryKey;autoIncrement"`
    UserID uint `gorm:"column:user_id;fk:users"`                        // users.<its primary key>
    ShopID uint `gorm:"column:shop_id;fk:shops.id;fk_on_delete:SET NULL;nullable"`
    ItemID uint `gorm:"column:item_id;fk:items.id;fk_on_delete:RESTRICT;fk_on_update:NO ACTION"`
}
```

- `fk:table` points at the first primary key column of that table. `fk:table.column` points at a column you choose.
- Without `fk_on_delete` / `fk_on_update`, both are `CASCADE`. Deleting a user then deletes their orders.
- Foreign keys are added at the end, after all tables exist. So the order of models in `UseModel` doesn't matter.
- If the target table can't be found, EVO logs a warning and skips that foreign key.
- The constraint is named `fk_` plus a hash.
- EVO only checks that the foreign key exists. If you change `fk_on_delete` later, the old constraint stays. Drop it by hand and migrate again.
- SQLite: EVO doesn't create foreign keys. See [SQLite](sqlite.md).

### On update

```go
UpdatedAt time.Time `gorm:"column:updated_at;on_update:CURRENT_TIMESTAMP"`
```

On MySQL this adds `ON UPDATE CURRENT_TIMESTAMP` to the column. On Postgres EVO creates a trigger that sets the column to `CURRENT_TIMESTAMP` on every update. SQLite ignores it.

### Comment

```go
Code string `gorm:"column:code;size:20;comment:short code shown on invoices"`
```

Write the comment without quotes. Quotes would end up inside the comment.

### Charset and collation (MySQL only)

```go
Code string `gorm:"column:code;size:20;charset:latin1;collate:latin1_bin"`
```

### Skip a field

```go
Score int `gorm:"-:migration"` // GORM still reads and writes it, migration ignores it
Temp  int `gorm:"-"`           // GORM ignores it completely
```

## Table options (MySQL only)

Add these methods to a model to set its engine, charset and collation:

```go
func (User) TableEngine() string    { return "InnoDB" }
func (User) TableCharset() string   { return "utf8mb4" }
func (User) TableCollation() string { return "utf8mb4_bin" }
```

Or change the defaults for every table. Call these before the migration runs:

```go
db.SetDefaultEngine("InnoDB")             // default: INNODB
db.SetDefaultCharset("utf8mb4")           // default: utf8mb4
db.SetDefaultCollation("utf8mb4_bin")     // default: utf8mb4_unicode_ci
```

## Versioned migrations

Some changes can't come from tags: renaming a column, moving data, filling a new column. For these, add a `Migration` method to the model. It gets the table's current version and returns a list of steps.

```go
import "github.com/getevo/evo/v2/lib/db/schema"

type Product struct {
    ID    uint    `gorm:"column:id;primaryKey;autoIncrement"`
    Name  string  `gorm:"column:name;size:200"`
    Price float64 `gorm:"column:price;precision:10;scale:2;default:0"`
    Slug  string  `gorm:"column:slug;size:200;index"`
}

func (Product) TableName() string { return "product" }

func (Product) Migration(currentVersion string) []schema.Migration {
    return []schema.Migration{
        {Version: "1.0.0", Query: "UPDATE product SET slug = LOWER(REPLACE(name, ' ', '-')) WHERE slug = ''"},
        {Version: "1.1.0", Query: "UPDATE product SET price = 0 WHERE price < 0"},
        {Version: "1.2.0", Query: "INSERT INTO product (name, slug) VALUES ('Gift card', 'gift-card')"},
    }
}
```

How it works:

- Each table has a version. A new table starts at `0.0.0`.
- On each run, EVO runs every step whose version is higher than the table's version, in the order you listed them. Then it saves the highest version it ran.
- So on a new database all three steps run once. Later you add `1.3.0`, and only that one runs.
- These steps run after the table changes and before the foreign keys.
- A step with `Version: "*"` runs on every migration run that does work. Make it safe to repeat.

Rules to follow:

- Keep the list in ascending version order.
- Put one SQL statement in each step.
- Write SQL for your database. The steps are run as you wrote them.
- Only return the list. Don't run queries inside `Migration()`, and don't build the SQL from the time or random values. EVO also calls this method to compute the schema hash, on every `DoMigration`. Changing text means a changed hash, so the migration would run on every boot.
- Use a value receiver (`func (Product) Migration`), like the example. With a pointer receiver EVO won't find the method when you register `Product{}`.

Where the version is stored:

| Database | Where |
|---|---|
| MySQL / MariaDB | the table comment |
| PostgreSQL | `COMMENT ON TABLE` |
| SQLite | the `_schema_meta` table |

On MySQL and Postgres the table comment belongs to EVO. Don't use it for your own notes.

## Differences between databases

### MySQL and MariaDB

- `uint` fields become `unsigned` columns.
- EVO never changes an existing column from signed to unsigned, or back. Doing so can break foreign keys.
- A foreign key column copies the signedness of the column it points to. MySQL won't link a signed column to an unsigned one.
- MariaDB has no real `json` type, so EVO uses `longtext` there. It finds MariaDB on its own.
- Column changes use `ALTER TABLE ... MODIFY COLUMN`. A changed primary key is dropped and added again.

More in [MySQL Driver](mysql.md).

### PostgreSQL

- Auto increment columns become `SERIAL` or `BIGSERIAL`.
- `unsigned` doesn't exist in Postgres, so EVO removes it from the type.
- When you add a `NOT NULL` column to a table that has rows, EVO fills the rows with a zero value (`''`, `0`, `false`), then removes that default again.
- Some type changes get a `USING` clause, for example text to integer.
- Vector columns for embeddings work with pgvector. See [Vector Columns](vector.md).

More in [PostgreSQL Driver](pgsql.md).

### SQLite

- SQLite can't change an existing column. If a type, default or null rule changed, the dry run shows a `--` comment, but nothing changes.
- EVO doesn't create foreign keys on SQLite.
- `fulltext`, `on_update`, `comment`, `charset` and `collate` are ignored.
- A new `NOT NULL` column on a table with rows gets a fixed default (`''`, `0`, or `'0001-01-01 00:00:00'` for times).
- In-memory databases use a single connection. See the warning in [SQLite](sqlite.md).

## What changed recently

If you upgrade EVO, here is what you'll see.

- The first boot after the upgrade runs one extra migration pass. The schema hash now also covers indexes, foreign keys, comments, engine, charset and versioned migrations, so the old hash doesn't match. The pass is safe: on an unchanged database it changes nothing, or only fixes things that were really wrong.
- MySQL keeps `unsigned`. Before, `uint` fields were created as signed columns. EVO now creates them unsigned, but it never changes the signedness of a column that already exists. Old signed columns stay signed.
- Types with more than one word are no longer cut. Before, `type:double precision` became `double`, and `type:int unsigned` became `int`.
- `FULLTEXT` indexes are kept. Before, they could be dropped or created again on each run.
- `fk:table` works on a fresh database on MySQL and Postgres. Before, the target table had to exist already, so the foreign key was skipped on the first run.
- Running the migration twice on an unchanged model now does nothing on MySQL, MariaDB, Postgres and SQLite. Before, some columns showed a change on every run.
- Empty `types.StringArray`, `types.IntArray` and `types.Int64Array` are saved as `[]`, not `NULL`. Reading a `NULL` gives an empty value, not an error.
- In-memory SQLite now uses one connection, so all your queries see the same data. Inside `db.Transaction(func(tx *gorm.DB) error {...})`, use `tx`. Don't call the outer `db` there: it waits for the connection that `tx` holds, and your app hangs.

## Common problems

**I started the app, but no tables were created.**
The migration doesn't run on its own. Start with `--migration-do`, or call `db.DoMigration()`. Also check that `db.UseModel` runs before that.

**My `WhenReady()` fails because a table is missing.**
`--migration-do` runs after `WhenReady()`. Call `db.DoMigration()` in `Register()` instead.

**I changed a column by hand and EVO doesn't fix it.**
Nothing in the models changed, so the hash matches and EVO skips the run. Use `--migration-do --migration-force`.

**The migration runs on every boot.**
Your `Migration()` method probably returns different text each time, for example a timestamp. Return fixed SQL.

**An index I created by hand disappeared.**
EVO drops indexes that aren't in the model. Add the index to the model with an `index` tag.

**MySQL error 3780 about incompatible foreign key columns.**
The two columns differ in signedness. EVO now copies the sign of the target column. Make sure both fields use the same Go integer type.

**"failed to acquire migration lock" on MySQL.**
Another copy of your app was migrating for more than 120 seconds. Wait for it to finish, then start again.

**`--strict` dropped a column I still needed.**
`--strict` deletes columns that aren't in the model. Only use it after a dry run.

**My `fk` tag does nothing on SQLite.**
That's expected. EVO doesn't create foreign keys on SQLite. Write the table by hand if you need them.

**The dry run on Postgres always shows some `DO $$ ... $$` lines.**
Those come from enum columns. They make sure the enum type and its values exist, and they are safe to run again.

#### [< Table of Contents](https://github.com/getevo/evo#table-of-contents)
