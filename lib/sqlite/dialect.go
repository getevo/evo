package sqlite

import (
	"fmt"
	"strings"

	"github.com/getevo/evo/v2/lib/db/schema"
	"github.com/getevo/evo/v2/lib/log"
	"gorm.io/gorm"
)

// SQLiteDialect implements schema.Dialect for SQLite.
type SQLiteDialect struct{}

func (s *SQLiteDialect) Name() string {
	return "sqlite"
}

func (s *SQLiteDialect) Quote(name string) string {
	return `"` + name + `"`
}

func (s *SQLiteDialect) GetCurrentDatabase(db *gorm.DB) string {
	return "main"
}

func (s *SQLiteDialect) GetTableVersion(db *gorm.DB, database, tableName string) string {
	var ver string
	if err := db.Raw(`SELECT version FROM "_schema_meta" WHERE table_name = ?`, tableName).Scan(&ver).Error; err != nil {
		return "0.0.0"
	}
	if ver == "" {
		return "0.0.0"
	}
	return ver
}

func (s *SQLiteDialect) SetTableVersionSQL(tableName, version string) string {
	return fmt.Sprintf(`INSERT OR REPLACE INTO "_schema_meta" ("table_name","version") VALUES ('%s','%s');`,
		strings.ReplaceAll(tableName, "'", "''"),
		strings.ReplaceAll(version, "'", "''"))
}

func (s *SQLiteDialect) GetJoinConstraints(db *gorm.DB, database string) []schema.JoinConstraint {
	// Get all table names
	var tables []struct {
		Name string `gorm:"column:name"`
	}
	db.Raw(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '\_%' ESCAPE '\'`).Scan(&tables)

	var result []schema.JoinConstraint
	for _, t := range tables {
		var fks []sqForeignKey
		db.Raw(fmt.Sprintf(`PRAGMA foreign_key_list("%s")`, t.Name)).Scan(&fks)
		for _, fk := range fks {
			result = append(result, schema.JoinConstraint{
				Table:            t.Name,
				Column:           fk.From,
				ReferencedTable:  fk.Table,
				ReferencedColumn: fk.To,
			})
		}
	}
	return result
}

func (s *SQLiteDialect) GenerateMigration(db *gorm.DB, database string, stmts []*gorm.Statement, models []any) schema.MigrationResult {
	return generateMigration(db, database, stmts, models)
}

// AcquireMigrationLock is a no-op for SQLite (uses file-level locking).
func (s *SQLiteDialect) AcquireMigrationLock(db *gorm.DB) error {
	return nil
}

// ReleaseMigrationLock is a no-op for SQLite.
func (s *SQLiteDialect) ReleaseMigrationLock(db *gorm.DB) {}

func (s *SQLiteDialect) BootstrapHistoryTable(db *gorm.DB) error {
	err := db.Exec(`CREATE TABLE IF NOT EXISTS "schema_migration" (
  "id" INTEGER PRIMARY KEY AUTOINCREMENT,
  "hash" CHAR(32) NOT NULL,
  "status" TEXT NOT NULL,
  "executed_queries" INTEGER NOT NULL DEFAULT 0,
  "error_message" TEXT,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);`).Error
	if err != nil {
		return err
	}
	err = db.Exec(`CREATE TABLE IF NOT EXISTS "_schema_meta" (
  "table_name" TEXT PRIMARY KEY,
  "version" TEXT NOT NULL DEFAULT '0.0.0'
);`).Error
	if err != nil {
		log.Error("failed to create _schema_meta table", "error", err)
	}
	return err
}
