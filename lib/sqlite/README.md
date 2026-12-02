# sqlite

The SQLite database driver for evo. It's pure Go (built on `glebarez/sqlite`), so you don't need CGO or a C compiler.

```yaml
# config.yml
Database:
  Enabled: true
  Type: sqlite
  Server: ./app.db   # file path; leave empty for an in-memory database
```

```go
import (
    "github.com/getevo/evo/v2"
    "github.com/getevo/evo/v2/lib/sqlite"
)

func main() {
    evo.Setup(sqlite.Driver{})
    db := evo.GetDBO()
    db.AutoMigrate(&User{})
    evo.Run()
}
```

What it sets up for you:

- Foreign keys are on for every connection (`_pragma=foreign_keys(1)` is added to the DSN).
- WAL journal mode, so reads don't block writes.
- A private `:memory:` database keeps one connection, so your data doesn't disappear between queries.
- evo migrations (`--migration-do`, `--migration-dry-run`) work with SQLite.

For standalone scripts that call `gorm.Open` yourself, call `sqlite.RegisterDialect()` first so evo's schema tools know SQLite.

Full guide: [docs/sqlite.md](../../docs/sqlite.md).
