package sqlite

import (
	"strings"

	dbpkg "github.com/getevo/evo/v2/lib/db"
	"github.com/getevo/evo/v2/lib/db/schema"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// Driver implements db.Driver for SQLite.
type Driver struct{}

func (Driver) Name() string { return "sqlite" }

func (Driver) Open(config dbpkg.DriverConfig, gormConfig *gorm.Config) (*gorm.DB, error) {
	schema.RegisterDialect("sqlite", &SQLiteDialect{})
	dsn := config.Server
	if dsn == "" {
		dsn = ":memory:"
	}
	// Pragmas set with Exec reach one pooled connection only; set in the DSN
	// they run on every connection the pool opens.
	if !strings.Contains(dsn, "_pragma=foreign_keys") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		dsn += sep + "_pragma=foreign_keys(1)"
	}
	db, err := gorm.Open(sqlite.Open(dsn), gormConfig)
	if err != nil {
		return db, err
	}
	// Every connection to a private in-memory database opens a new, empty
	// database, so the pool is kept to the one connection that has the data.
	if isPrivateMemory(dsn) {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.SetMaxOpenConns(1)
		}
	}
	// WAL journal mode for better concurrency; it is stored in the file.
	db.Exec("PRAGMA journal_mode = WAL")
	return db, nil
}

// isPrivateMemory reports whether a DSN opens an in-memory database that is
// not shared between connections.
func isPrivateMemory(dsn string) bool {
	memory := strings.HasPrefix(dsn, ":memory:") || strings.HasPrefix(dsn, "file::memory:") || strings.Contains(dsn, "mode=memory")
	return memory && !strings.Contains(dsn, "cache=shared")
}

func (Driver) GetMigrationScript(db *gorm.DB) []string {
	return schema.GetMigrationScript(db)
}

// RegisterDialect registers the SQLite dialect without opening a connection.
// Use this in standalone test scripts that connect directly via gorm.Open.
func RegisterDialect() {
	schema.RegisterDialect("sqlite", &SQLiteDialect{})
}
