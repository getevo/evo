package sqlite

import (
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
	db, err := gorm.Open(sqlite.Open(dsn), gormConfig)
	if err != nil {
		return db, err
	}
	// Enable foreign keys and WAL journal mode for better concurrency.
	db.Exec("PRAGMA foreign_keys = ON")
	db.Exec("PRAGMA journal_mode = WAL")
	return db, nil
}

func (Driver) GetMigrationScript(db *gorm.DB) []string {
	return schema.GetMigrationScript(db)
}

// RegisterDialect registers the SQLite dialect without opening a connection.
// Use this in standalone test scripts that connect directly via gorm.Open.
func RegisterDialect() {
	schema.RegisterDialect("sqlite", &SQLiteDialect{})
}
