package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	"github.com/getevo/evo/v2/lib/db/schema"
	"github.com/getevo/evo/v2/lib/log"
	"gorm.io/gorm"
)

const migrationLockName = "schema_migration_lock"

// AcquireMigrationLock takes the MySQL named lock on one pinned connection.
// GET_LOCK belongs to a session, so RELEASE_LOCK must run on that same
// session; through the pool it could land on another one and do nothing.
// With a single-connection pool (or no *sql.DB) the pool is used directly:
// pinning its only connection would block the migration itself.
func (m *MySQLDialect) AcquireMigrationLock(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil || sqlDB.Stats().MaxOpenConnections == 1 {
		var result int
		if err := db.Raw("SELECT GET_LOCK(?, 120)", migrationLockName).Scan(&result).Error; err != nil {
			return fmt.Errorf("failed to execute GET_LOCK: %w", err)
		}
		if result != 1 {
			return fmt.Errorf("failed to acquire migration lock (GET_LOCK returned %d)", result)
		}
		return nil
	}

	var ctx = context.Background()
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("failed to get a connection for the migration lock: %w", err)
	}
	var result sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 120)", migrationLockName).Scan(&result); err != nil {
		conn.Close()
		return fmt.Errorf("failed to execute GET_LOCK: %w", err)
	}
	if !result.Valid || result.Int64 != 1 {
		conn.Close()
		return fmt.Errorf("failed to acquire migration lock (GET_LOCK returned %v)", result.Int64)
	}
	m.lockMu.Lock()
	m.lockConn = conn
	m.lockMu.Unlock()
	return nil
}

func (m *MySQLDialect) ReleaseMigrationLock(db *gorm.DB) {
	m.lockMu.Lock()
	conn := m.lockConn
	m.lockConn = nil
	m.lockMu.Unlock()

	if conn == nil {
		if err := db.Exec("SELECT RELEASE_LOCK(?)", migrationLockName).Error; err != nil {
			log.Error("failed to release migration lock", "error", err)
		}
		return
	}
	if _, err := conn.ExecContext(context.Background(), "SELECT RELEASE_LOCK(?)", migrationLockName); err != nil {
		log.Error("failed to release migration lock", "error", err)
	}
	if err := conn.Close(); err != nil {
		log.Error("failed to close migration lock connection", "error", err)
	}
}

func (m *MySQLDialect) BootstrapHistoryTable(db *gorm.DB) error {
	return db.Exec(`CREATE TABLE IF NOT EXISTS ` + "`schema_migration`" + ` (
  ` + "`id`" + ` BIGINT AUTO_INCREMENT PRIMARY KEY,
  ` + "`hash`" + ` CHAR(32) NOT NULL,
  ` + "`status`" + ` ENUM('success','failed') NOT NULL,
  ` + "`executed_queries`" + ` INT NOT NULL DEFAULT 0,
  ` + "`error_message`" + ` TEXT,
  ` + "`created_at`" + ` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;`).Error
}

// MySQLDialect implements schema.Dialect for MySQL/MariaDB.
type MySQLDialect struct {
	lockMu   sync.Mutex
	lockConn *sql.Conn // session holding the migration lock, if pinned
}

func (m *MySQLDialect) Name() string {
	return "mysql"
}

func (m *MySQLDialect) Quote(name string) string {
	return quote(name)
}

func (m *MySQLDialect) GetCurrentDatabase(db *gorm.DB) string {
	var database string
	if err := db.Raw("SELECT DATABASE();").Scan(&database).Error; err != nil {
		log.Error("failed to get current database", "error", err)
		return ""
	}
	return database
}

func (m *MySQLDialect) GenerateMigration(db *gorm.DB, database string, stmts []*gorm.Statement, models []any) schema.MigrationResult {
	return generateMigration(db, database, stmts, models)
}

func (m *MySQLDialect) GetTableVersion(db *gorm.DB, database, tableName string) string {
	var comment string
	if err := db.Raw("SELECT table_comment FROM INFORMATION_SCHEMA.TABLES WHERE table_schema=? AND table_name=?", database, tableName).Scan(&comment).Error; err != nil {
		log.Error("failed to get table version", "error", err, "table", tableName)
		return ""
	}
	return comment
}

func (m *MySQLDialect) SetTableVersionSQL(tableName, version string) string {
	return fmt.Sprintf("ALTER TABLE `%s` COMMENT '%s';", tableName, strings.ReplaceAll(version, "'", "''"))
}

func (m *MySQLDialect) GetJoinConstraints(db *gorm.DB, database string) []schema.JoinConstraint {
	var raw []remoteConstraint
	db.Raw(`SELECT CONSTRAINT_NAME, TABLE_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME, REFERENCED_TABLE_SCHEMA
		FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
		WHERE REFERENCED_TABLE_SCHEMA = ?`, database).Scan(&raw)
	var result []schema.JoinConstraint
	for _, c := range raw {
		result = append(result, schema.JoinConstraint{
			Table:            c.Table,
			Column:           c.Column,
			ReferencedTable:  c.ReferencedTable,
			ReferencedColumn: c.ReferencedColumn,
		})
	}
	return result
}
