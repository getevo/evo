package pgsql

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/db/schema"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// These tests use the same database as the vector tests (EVO_PG_DSN) and
// skip without it.

func expectNothingPending(t *testing.T, db *gorm.DB, models ...any) {
	t.Helper()
	if pending := pendingStatements(t, db, models...); len(pending) > 0 {
		t.Fatalf("an unchanged model would still run %d statements:\n%s", len(pending), strings.Join(pending, "\n"))
	}
}

// --- multi-word column types ---

type fixMultiWord struct {
	ID      uint      `gorm:"column:id;primaryKey;autoIncrement"`
	Name    string    `gorm:"column:name;type:character varying(100)"`
	At      time.Time `gorm:"column:at;type:timestamp with time zone"`
	Ratio   float64   `gorm:"column:ratio;type:double precision"`
	Price   float64   `gorm:"column:price;precision:10;scale:2"`
	Counter int       `gorm:"column:counter;type:int unsigned"`
}

func (fixMultiWord) TableName() string { return "evo_fix_multiword" }

func TestMultiWordColumnTypes(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_multiword" CASCADE`)

	migrate(t, db, fixMultiWord{})

	var cols []struct {
		Name   string `gorm:"column:column_name"`
		Type   string `gorm:"column:data_type"`
		Length *int   `gorm:"column:character_maximum_length"`
	}
	db.Raw(`SELECT column_name, data_type, character_maximum_length FROM information_schema.columns
		WHERE table_schema='public' AND table_name='evo_fix_multiword'`).Scan(&cols)
	want := map[string]string{
		"name":  "character varying",
		"at":    "timestamp with time zone",
		"ratio": "double precision",
		"price": "numeric",
	}
	for _, c := range cols {
		if w, ok := want[c.Name]; ok && c.Type != w {
			t.Errorf("column %s: type %s, want %s", c.Name, c.Type, w)
		}
		if c.Name == "name" && (c.Length == nil || *c.Length != 100) {
			t.Errorf("column name: length %v, want 100", c.Length)
		}
	}
	expectNothingPending(t, db, fixMultiWord{})
}

// --- fk:table shorthand on a fresh database ---

type fixFKChild struct {
	ID       uint `gorm:"column:id;primaryKey;autoIncrement"`
	ParentID uint `gorm:"column:parent_id;fk:evo_fix_fk_parent"`
}

func (fixFKChild) TableName() string { return "evo_fix_fk_child" }

type fixFKParent struct {
	ID   uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:50"`
}

func (fixFKParent) TableName() string { return "evo_fix_fk_parent" }

func TestForeignKeyShorthandOnFreshDatabase(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_fk_child" CASCADE`)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_fk_parent" CASCADE`)

	migrate(t, db, fixFKChild{}, fixFKParent{})

	var n int64
	db.Raw(`SELECT count(*) FROM pg_constraint con JOIN pg_class cl ON cl.oid = con.conrelid
		WHERE con.contype = 'f' AND cl.relname = 'evo_fix_fk_child'`).Scan(&n)
	if n != 1 {
		t.Fatalf("expected 1 foreign key on evo_fix_fk_child, got %d", n)
	}
	expectNothingPending(t, db, fixFKChild{}, fixFKParent{})
}

// --- FULLTEXT indexes ---

type fixFullText struct {
	ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Title string `gorm:"column:title;size:100;fulltext"`
	Body  string `gorm:"column:body;type:text;index:ft_body_idx,class:FULLTEXT"`
}

func (fixFullText) TableName() string { return "evo_fix_fulltext" }

func TestFullTextIndexIsNotRecreated(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_fulltext" CASCADE`)

	migrate(t, db, fixFullText{})
	expectNothingPending(t, db, fixFullText{})

	var names []string
	db.Raw(`SELECT indexname FROM pg_indexes WHERE schemaname='public' AND tablename='evo_fix_fulltext' ORDER BY indexname`).Scan(&names)
	if strings.Join(names, ",") != "evo_fix_fulltext_pkey,ft_body_idx,ft_evo_fix_fulltext" {
		t.Fatalf("unexpected indexes: %v", names)
	}
}

// --- ON UPDATE trigger after a dry run ---

type fixTrigger struct {
	ID        uint      `gorm:"column:id;primaryKey;autoIncrement"`
	Name      string    `gorm:"column:name;size:50"`
	UpdatedAt time.Time `gorm:"column:updated_at;on_update:CURRENT_TIMESTAMP"`
}

func (fixTrigger) TableName() string { return "evo_fix_trigger" }

func TestTriggerFunctionEmittedAfterDryRun(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_trigger" CASCADE`)
	db.Exec(`DROP FUNCTION IF EXISTS update_evo_fix_trigger_updated_at_column() CASCADE`)

	// A dry run first, on the same dialect, as GetMigrationScript callers do.
	pendingStatements(t, db, fixTrigger{})
	migrate(t, db, fixTrigger{})

	var n int64
	db.Raw(`SELECT count(*) FROM pg_trigger WHERE tgname = 'set_updated_at_evo_fix_trigger'`).Scan(&n)
	if n != 1 {
		t.Fatalf("trigger missing")
	}
	expectNothingPending(t, db, fixTrigger{})
}

// --- quotes in comments and defaults ---

type fixQuoteV1 struct {
	ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Label string `gorm:"column:label;size:50;default:a;comment:plain"`
}

func (fixQuoteV1) TableName() string { return "evo_fix_quote" }

type fixQuoteV2 struct {
	ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Label string `gorm:"column:label;size:50;default:it's;comment:it's here"`
}

func (fixQuoteV2) TableName() string { return "evo_fix_quote" }

func TestQuotesInChangedDefaultAndComment(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_quote" CASCADE`)

	migrate(t, db, fixQuoteV1{})
	migrate(t, db, fixQuoteV2{})
	expectNothingPending(t, db, fixQuoteV2{})

	var comment string
	db.Raw(`SELECT col_description('evo_fix_quote'::regclass, 2)`).Scan(&comment)
	if comment != "it's here" {
		t.Fatalf("comment = %q", comment)
	}
}

// --- NOT NULL column added to an existing table ---

type fixAddV1 struct {
	ID uint `gorm:"column:id;primaryKey;autoIncrement"`
}

func (fixAddV1) TableName() string { return "evo_fix_add" }

type fixAddV2 struct {
	ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Extra string `gorm:"column:extra;size:20"`
	Count int    `gorm:"column:count"`
}

func (fixAddV2) TableName() string { return "evo_fix_add" }

func TestAddNotNullColumnThenNothingPending(t *testing.T) {
	db := openVectorDB(t)
	db.Exec(`DROP TABLE IF EXISTS "evo_fix_add" CASCADE`)
	migrate(t, db, fixAddV1{})
	db.Exec(`INSERT INTO "evo_fix_add" DEFAULT VALUES`)

	migrate(t, db, fixAddV2{})
	expectNothingPending(t, db, fixAddV2{})
}

// --- migration lock ---

func TestMigrationLockHeldOnOneSession(t *testing.T) {
	db := openVectorDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// Connections go straight back and close: an unpinned lock would vanish
	// with its session.
	sqlDB.SetMaxIdleConns(0)

	other, err := gorm.Open(postgres.Open(os.Getenv("EVO_PG_DSN")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	otherSQL, _ := other.DB()
	defer otherSQL.Close()
	conn, err := otherSQL.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	try := func() bool {
		var ok bool
		if err := conn.QueryRowContext(t.Context(), `SELECT pg_try_advisory_lock(hashtext('schema_migration_lock'))`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if ok {
			conn.ExecContext(t.Context(), `SELECT pg_advisory_unlock(hashtext('schema_migration_lock'))`)
		}
		return ok
	}

	d := schema.GetDialect()
	if err := d.AcquireMigrationLock(db); err != nil {
		t.Fatal(err)
	}
	if try() {
		d.ReleaseMigrationLock(db)
		t.Fatal("lock was not held after AcquireMigrationLock")
	}
	d.ReleaseMigrationLock(db)
	if !try() {
		t.Fatal("lock still held after ReleaseMigrationLock")
	}
}
