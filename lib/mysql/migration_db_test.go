package mysql

// Real-database tests for the MySQL/MariaDB migrator. They run only when a DSN
// is given, e.g.
//
//	EVO_MYSQL_DSN="root:pass@tcp(127.0.0.1:3306)/evo_test?parseTime=true" \
//	EVO_MARIADB_DSN="root:pass@tcp(127.0.0.1:3307)/evo_test?parseTime=true" \
//	go test ./lib/mysql/...
//
// Without them they skip. The database must be a throwaway one: the tests
// drop and create their own tables in it.

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/db/schema"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type dbAuthor struct {
	ID        uint       `gorm:"column:id;primaryKey;autoIncrement"`
	Name      string     `gorm:"column:name;size:100;unique"`
	Code      string     `gorm:"column:code;size:20;charset:latin1;collate:latin1_bin;comment:short code"`
	Age       uint32     `gorm:"column:age"`
	Level     int8       `gorm:"column:level;default:1"`
	Rank      uint16     `gorm:"column:rank;type:mediumint unsigned"`
	Balance   float64    `gorm:"column:balance;precision:12;scale:2;default:0"`
	Ratio     float64    `gorm:"column:ratio"`
	Active    bool       `gorm:"column:active;default:true"`
	Bio       string     `gorm:"column:bio;type:text"`
	Status    string     `gorm:"column:status;type:enum('new','old');default:new"`
	CreatedAt time.Time  `gorm:"column:created_at"`
	DeletedAt *time.Time `gorm:"column:deleted_at"`
}

func (dbAuthor) TableName() string { return "evo_fix_author" }

type dbPost struct {
	ID       uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	AuthorID uint   `gorm:"column:author_id;fk:evo_fix_author"`
	Title    string `gorm:"column:title;size:200;fulltext"`
	Body     string `gorm:"column:body;type:text;fulltext"`
	Tags     string `gorm:"column:tags;size:100;index:ft_tags,class:FULLTEXT"`
	Slug     string `gorm:"column:slug;size:100;index"`
}

func (dbPost) TableName() string { return "evo_fix_post" }

// dbPostV1 is evo_fix_post before the FULLTEXT index on tags was added.
type dbPostV1 struct {
	ID       uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	AuthorID uint   `gorm:"column:author_id;fk:evo_fix_author"`
	Title    string `gorm:"column:title;size:200;fulltext"`
	Body     string `gorm:"column:body;type:text;fulltext"`
	Tags     string `gorm:"column:tags;size:100"`
	Slug     string `gorm:"column:slug;size:100;index"`
}

func (dbPostV1) TableName() string { return "evo_fix_post" }

// dbLegacyUser maps a table that an older evo created with a signed id.
type dbLegacyUser struct {
	ID   uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:50"`
}

func (dbLegacyUser) TableName() string { return "evo_fix_legacy_user" }

type dbLegacyOrder struct {
	ID     uint `gorm:"column:id;primaryKey;autoIncrement"`
	UserID uint `gorm:"column:user_id;fk:evo_fix_legacy_user"`
}

func (dbLegacyOrder) TableName() string { return "evo_fix_legacy_order" }

var testTables = []string{"evo_fix_legacy_order", "evo_fix_legacy_user", "evo_fix_post", "evo_fix_author"}

// forEachServer runs fn against every server whose DSN env var is set.
func forEachServer(t *testing.T, fn func(t *testing.T, db *gorm.DB)) {
	var ran bool
	for _, env := range []string{"EVO_MYSQL_DSN", "EVO_MARIADB_DSN"} {
		dsn := os.Getenv(env)
		if dsn == "" {
			continue
		}
		ran = true
		t.Run(env, func(t *testing.T) {
			db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Discard})
			if err != nil {
				t.Fatalf("cannot reach the database: %v", err)
			}
			sqlDB, _ := db.DB()
			t.Cleanup(func() { sqlDB.Close() })
			schema.SetDialect(&MySQLDialect{})
			dropTables(t, db)
			t.Cleanup(func() { dropTables(t, db) })
			fn(t, db)
		})
	}
	if !ran {
		t.Skip("EVO_MYSQL_DSN and EVO_MARIADB_DSN are not set")
	}
}

func dropTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	db.Exec("SET FOREIGN_KEY_CHECKS=0")
	for _, name := range testTables {
		if err := db.Exec("DROP TABLE IF EXISTS " + quote(name)).Error; err != nil {
			t.Fatalf("drop %s: %v", name, err)
		}
	}
	db.Exec("SET FOREIGN_KEY_CHECKS=1")
}

// pending returns the executable statements the migrator would run now.
func pending(t *testing.T, db *gorm.DB, models ...any) []string {
	t.Helper()
	schema.ResetMigrations()
	schema.UseModel(db, models...)
	return executable(schema.GetMigrationScript(db))
}

// migrate runs the generated script the way DoMigration does.
func migrate(t *testing.T, db *gorm.DB, models ...any) []string {
	t.Helper()
	queries := pending(t, db, models...)
	for _, q := range queries {
		if err := db.Exec(q).Error; err != nil {
			t.Fatalf("statement failed: %s\n%v", q, err)
		}
	}
	return queries
}

func TestMigrationIsIdempotent(t *testing.T) {
	forEachServer(t, func(t *testing.T, db *gorm.DB) {
		migrate(t, db, &dbAuthor{}, &dbPost{})
		if q := pending(t, db, &dbAuthor{}, &dbPost{}); len(q) != 0 {
			t.Fatalf("second run must be empty, got:\n%s", strings.Join(q, "\n"))
		}

		var fk int64
		db.Raw(`SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'evo_fix_post' AND REFERENCED_TABLE_NAME = 'evo_fix_author'`).Scan(&fk)
		if fk != 1 {
			t.Fatalf("fk:evo_fix_author was not created on a fresh database")
		}

		var columnType string
		db.Raw(`SELECT COLUMN_TYPE FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'evo_fix_author' AND COLUMN_NAME = 'age'`).Scan(&columnType)
		if !strings.Contains(columnType, "unsigned") {
			t.Fatalf("uint32 column created as %q", columnType)
		}
	})
}

func TestMigrationAddsFullTextIndexToExistingTable(t *testing.T) {
	forEachServer(t, func(t *testing.T, db *gorm.DB) {
		migrate(t, db, &dbAuthor{}, &dbPostV1{})
		migrate(t, db, &dbAuthor{}, &dbPost{})

		var indexType string
		db.Raw(`SELECT INDEX_TYPE FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'evo_fix_post' AND INDEX_NAME = 'ft_tags'`).Scan(&indexType)
		if indexType != "FULLTEXT" {
			t.Fatalf("ft_tags index type %q, want FULLTEXT", indexType)
		}
		if q := pending(t, db, &dbAuthor{}, &dbPost{}); len(q) != 0 {
			t.Fatalf("second run must be empty, got:\n%s", strings.Join(q, "\n"))
		}
	})
}

func TestMigrationKeepsLegacySignedColumns(t *testing.T) {
	forEachServer(t, func(t *testing.T, db *gorm.DB) {
		// What an older evo created for dbLegacyUser: a signed id.
		if err := db.Exec("CREATE TABLE `evo_fix_legacy_user` (`id` bigint(20) NOT NULL AUTO_INCREMENT, `name` varchar(50) NOT NULL, PRIMARY KEY (`id`)) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci ENGINE=InnoDB").Error; err != nil {
			t.Fatal(err)
		}
		migrate(t, db, &dbLegacyUser{}, &dbLegacyOrder{})
		if q := pending(t, db, &dbLegacyUser{}, &dbLegacyOrder{}); len(q) != 0 {
			t.Fatalf("second run must be empty, got:\n%s", strings.Join(q, "\n"))
		}
		var columnType string
		db.Raw(`SELECT COLUMN_TYPE FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'evo_fix_legacy_user' AND COLUMN_NAME = 'id'`).Scan(&columnType)
		if strings.Contains(columnType, "unsigned") {
			t.Fatalf("existing signed id was changed to %q", columnType)
		}
	})
}

func TestMigrationLockIsReleasedOnItsSession(t *testing.T) {
	forEachServer(t, func(t *testing.T, db *gorm.DB) {
		d := &MySQLDialect{}
		if err := d.AcquireMigrationLock(db); err != nil {
			t.Fatal(err)
		}
		var holder, mine int64
		db.Raw("SELECT IS_USED_LOCK(?)", migrationLockName).Scan(&holder)
		if d.lockConn == nil {
			t.Fatal("lock connection was not pinned")
		}
		if err := d.lockConn.QueryRowContext(t.Context(), "SELECT CONNECTION_ID()").Scan(&mine); err != nil {
			t.Fatal(err)
		}
		if holder != mine {
			t.Fatalf("lock held by session %d, pinned session is %d", holder, mine)
		}
		d.ReleaseMigrationLock(db)
		var free int64
		db.Raw("SELECT IS_FREE_LOCK(?)", migrationLockName).Scan(&free)
		if free != 1 {
			t.Fatal("migration lock is still held after release")
		}
	})
}
