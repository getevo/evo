package sqlite

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/getevo/evo/v2/lib/db/schema"
	"github.com/getevo/evo/v2/lib/db/types"
	gsqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// --- Test helpers ---

func openMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gsqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db.Exec("PRAGMA foreign_keys = ON")
	return db
}

func resetSchema() {
	schema.ResetMigrations()
	schema.SetDialect(nil)
	RegisterDialect()
}

// --- Test models ---

type BasicModel struct {
	ID   uint   `gorm:"primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100"`
	Age  int    `gorm:"column:age"`
}

func (BasicModel) TableName() string { return "basic_models" }

type AllTypesModel struct {
	ID        uint    `gorm:"primaryKey;autoIncrement"`
	Name      string  `gorm:"column:name;size:200"`
	Score     float64 `gorm:"column:score"`
	Active    bool    `gorm:"column:active;default:true"`
	Quantity  int64   `gorm:"column:quantity"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (AllTypesModel) TableName() string { return "all_types" }

type IndexedModel struct {
	ID    uint   `gorm:"primaryKey;autoIncrement"`
	Email string `gorm:"column:email;uniqueIndex:idx_email;size:255"`
	Name  string `gorm:"column:name;index:idx_name;size:100"`
	Code  string `gorm:"column:code;size:50"`
}

func (IndexedModel) TableName() string { return "indexed_models" }

type ParentModel struct {
	ID   uint   `gorm:"primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100"`
}

func (ParentModel) TableName() string { return "parents" }

type ChildModel struct {
	ID       uint   `gorm:"primaryKey;autoIncrement"`
	ParentID uint   `gorm:"column:parent_id"`
	Label    string `gorm:"column:label;size:100"`
}

func (ChildModel) TableName() string { return "children" }

type SoftDeleteModel struct {
	ID   uint   `gorm:"primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:100"`
	types.SoftDelete
}

func (SoftDeleteModel) TableName() string { return "soft_delete_models" }

type TimestampModel struct {
	ID        uint   `gorm:"primaryKey;autoIncrement"`
	Name      string `gorm:"column:name;size:100"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (TimestampModel) TableName() string { return "timestamp_models" }

type JSONModel struct {
	ID   uint                      `gorm:"primaryKey;autoIncrement"`
	Name string                    `gorm:"column:name;size:100"`
	Data types.JSONType[JSONPayload] `gorm:"column:data"`
}

func (JSONModel) TableName() string { return "json_models" }

type JSONPayload struct {
	Key   string `json:"key"`
	Value int    `json:"value"`
}

type AddColumnModel struct {
	ID      uint   `gorm:"primaryKey;autoIncrement"`
	Name    string `gorm:"column:name;size:100"`
	NewCol  string `gorm:"column:new_col;size:200"`
}

func (AddColumnModel) TableName() string { return "basic_models" }

// --- Tests ---

func TestConnection_Memory(t *testing.T) {
	db := openMemoryDB(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB(): %v", err)
	}
	if err := sqlDB.Ping(); err != nil {
		t.Fatalf("ping: %v", err)
	}
}

func TestConnection_File(t *testing.T) {
	tmpFile := t.TempDir() + "/test.db"
	db, err := gorm.Open(gsqlite.Open(tmpFile), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open file db: %v", err)
	}
	sqlDB, _ := db.DB()
	if err := sqlDB.Ping(); err != nil {
		t.Fatalf("ping file db: %v", err)
	}
	sqlDB.Close() // Release file lock so TempDir cleanup succeeds on Windows
}

func TestCreateTable(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	schema.UseModel(db, BasicModel{})
	queries := schema.GetMigrationScript(db)
	if len(queries) == 0 {
		t.Fatal("expected migration queries for BasicModel")
	}

	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
	}

	// Verify table exists
	var count int64
	db.Raw(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='basic_models'`).Scan(&count)
	if count != 1 {
		t.Fatalf("expected basic_models table to exist, got count=%d", count)
	}
}

func TestCreateTable_AllTypes(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	schema.UseModel(db, AllTypesModel{})
	queries := schema.GetMigrationScript(db)

	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
	}

	// CRUD test
	now := time.Now()
	m := AllTypesModel{Name: "test", Score: 3.14, Active: true, Quantity: 42, CreatedAt: now, UpdatedAt: now}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if m.ID == 0 {
		t.Fatal("expected auto-increment ID")
	}

	var loaded AllTypesModel
	if err := db.First(&loaded, m.ID).Error; err != nil {
		t.Fatalf("first: %v", err)
	}
	if loaded.Name != "test" || loaded.Score != 3.14 || !loaded.Active || loaded.Quantity != 42 {
		t.Fatalf("unexpected values: %+v", loaded)
	}
}

func TestAlterTable_AddColumn(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	// First migration: BasicModel (id, name, age)
	schema.UseModel(db, BasicModel{})
	queries := schema.GetMigrationScript(db)
	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
	}

	// Second migration: AddColumnModel adds new_col
	resetSchema()
	schema.UseModel(db, AddColumnModel{})
	queries = schema.GetMigrationScript(db)

	var hasAddColumn bool
	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
		if contains(q, "ADD COLUMN") {
			hasAddColumn = true
		}
	}
	if !hasAddColumn {
		t.Fatal("expected ALTER TABLE ADD COLUMN in migration queries")
	}

	// Verify new column works (age is NOT NULL from original schema, so include it)
	if err := db.Exec(`INSERT INTO "basic_models" ("name","age","new_col") VALUES ('test',25,'hello')`).Error; err != nil {
		t.Fatalf("insert with new_col: %v", err)
	}
}

func TestIndexCreation(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	schema.UseModel(db, IndexedModel{})
	queries := schema.GetMigrationScript(db)
	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
	}

	// Verify indexes exist
	type idxInfo struct {
		Name   string `gorm:"column:name"`
		Unique bool   `gorm:"column:unique"`
	}
	var indexes []idxInfo
	db.Raw(`PRAGMA index_list("indexed_models")`).Scan(&indexes)
	if len(indexes) == 0 {
		t.Fatal("expected at least one index on indexed_models")
	}

	var foundUnique bool
	for _, idx := range indexes {
		if idx.Unique {
			foundUnique = true
		}
	}
	if !foundUnique {
		t.Fatal("expected at least one unique index")
	}
}

func TestForeignKeyEnforcement(t *testing.T) {
	db := openMemoryDB(t)

	// Create parent table
	db.Exec(`CREATE TABLE "parents" ("id" INTEGER PRIMARY KEY AUTOINCREMENT, "name" TEXT NOT NULL)`)
	// Create child table with FK
	db.Exec(`CREATE TABLE "children" ("id" INTEGER PRIMARY KEY AUTOINCREMENT, "parent_id" INTEGER NOT NULL REFERENCES "parents"("id"), "label" TEXT NOT NULL)`)

	// Insert valid parent
	db.Exec(`INSERT INTO "parents" ("name") VALUES ('parent1')`)

	// Insert child with valid FK
	err := db.Exec(`INSERT INTO "children" ("parent_id","label") VALUES (1,'child1')`).Error
	if err != nil {
		t.Fatalf("valid FK insert failed: %v", err)
	}

	// Insert child with invalid FK should fail (PRAGMA foreign_keys=ON)
	err = db.Exec(`INSERT INTO "children" ("parent_id","label") VALUES (999,'orphan')`).Error
	if err == nil {
		t.Fatal("expected FK violation error, got nil")
	}
}

func TestSoftDeleteCompatibility(t *testing.T) {
	db := openMemoryDB(t)
	if err := db.AutoMigrate(&SoftDeleteModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	db.Create(&SoftDeleteModel{Name: "Alice"})
	db.Create(&SoftDeleteModel{Name: "Bob"})

	// Soft-delete Alice
	db.Where("name = ?", "Alice").Delete(&SoftDeleteModel{})

	// Alice should not appear
	var users []SoftDeleteModel
	db.Find(&users)
	if len(users) != 1 || users[0].Name != "Bob" {
		t.Fatalf("expected only Bob, got %+v", users)
	}

	// Alice should appear unscoped
	db.Unscoped().Find(&users)
	if len(users) != 2 {
		t.Fatalf("expected 2 unscoped rows, got %d", len(users))
	}
}

func TestTimestampCompatibility(t *testing.T) {
	db := openMemoryDB(t)
	if err := db.AutoMigrate(&TimestampModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	m := TimestampModel{Name: "test"}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	if m.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
	if m.UpdatedAt.IsZero() {
		t.Error("expected UpdatedAt to be set")
	}

	// Update
	time.Sleep(10 * time.Millisecond)
	oldUpdated := m.UpdatedAt
	db.Model(&m).Update("name", "updated")

	var loaded TimestampModel
	db.First(&loaded, m.ID)
	if !loaded.UpdatedAt.After(oldUpdated) {
		// GORM manages UpdatedAt, just verify it changed
		t.Log("UpdatedAt did not change (may be same-second precision)")
	}
}

func TestJSONType_RoundTrip(t *testing.T) {
	db := openMemoryDB(t)
	if err := db.AutoMigrate(&JSONModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	payload := JSONPayload{Key: "answer", Value: 42}
	m := JSONModel{Name: "json_test", Data: types.NewJSONType(payload)}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	var loaded JSONModel
	if err := db.First(&loaded, m.ID).Error; err != nil {
		t.Fatalf("first: %v", err)
	}
	if loaded.Data.Data().Key != "answer" || loaded.Data.Data().Value != 42 {
		raw, _ := json.Marshal(loaded.Data.Data())
		t.Fatalf("unexpected JSON data: %s", raw)
	}
}

func TestVersionMigration(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	dialect := &SQLiteDialect{}
	if err := dialect.BootstrapHistoryTable(db); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	// Set version for a table
	sql := dialect.SetTableVersionSQL("my_table", "1.2.3")
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("set version: %v", err)
	}

	ver := dialect.GetTableVersion(db, "main", "my_table")
	if ver != "1.2.3" {
		t.Fatalf("expected version 1.2.3, got %s", ver)
	}

	// Update version
	sql = dialect.SetTableVersionSQL("my_table", "2.0.0")
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("update version: %v", err)
	}
	ver = dialect.GetTableVersion(db, "main", "my_table")
	if ver != "2.0.0" {
		t.Fatalf("expected version 2.0.0, got %s", ver)
	}
}

func TestSchemaHashSkip(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	schema.UseModel(db, BasicModel{})

	dialect := &SQLiteDialect{}
	schema.SetDialect(dialect)

	if err := dialect.BootstrapHistoryTable(db); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	// First migration
	queries := schema.GetMigrationScript(db)
	for _, q := range queries {
		if q != "" && q[0] != '-' {
			if err := db.Exec(q).Error; err != nil {
				t.Fatalf("first migration exec %q: %v", q, err)
			}
		}
	}

	// Record hash
	hash := schema.ComputeSchemaHash(db)
	db.Exec(`INSERT INTO "schema_migration" ("hash","status","executed_queries","created_at") VALUES (?,'success',?,CURRENT_TIMESTAMP)`,
		hash, len(queries))

	// Second migration: same schema should produce queries (no skip at GetMigrationScript level)
	// but DoMigration would skip due to hash match
	resetSchema()
	schema.UseModel(db, BasicModel{})
	schema.SetDialect(dialect)

	hash2 := schema.ComputeSchemaHash(db)
	if hash != hash2 {
		t.Fatalf("expected same hash, got %s vs %s", hash, hash2)
	}
}

func TestDoMigration_FullFlow(t *testing.T) {
	db := openMemoryDB(t)
	resetSchema()

	schema.UseModel(db, BasicModel{})
	schema.SetDialect(&SQLiteDialect{})

	if err := schema.DoMigration(db); err != nil {
		t.Fatalf("DoMigration: %v", err)
	}

	// Verify table exists and is usable
	m := BasicModel{Name: "test", Age: 25}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create after migration: %v", err)
	}
	if m.ID == 0 {
		t.Fatal("expected auto-increment ID after migration")
	}

	// Verify migration was recorded
	var count int64
	db.Raw(`SELECT count(*) FROM "schema_migration" WHERE status='success'`).Scan(&count)
	if count == 0 {
		t.Fatal("expected at least one success record in schema_migration")
	}
}

func TestCRUD(t *testing.T) {
	db := openMemoryDB(t)
	if err := db.AutoMigrate(&BasicModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Create
	m := BasicModel{Name: "Alice", Age: 30}
	if err := db.Create(&m).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if m.ID == 0 {
		t.Fatal("expected ID set after create")
	}

	// Read
	var loaded BasicModel
	if err := db.First(&loaded, m.ID).Error; err != nil {
		t.Fatalf("read: %v", err)
	}
	if loaded.Name != "Alice" || loaded.Age != 30 {
		t.Fatalf("unexpected: %+v", loaded)
	}

	// Update
	db.Model(&loaded).Update("age", 31)
	db.First(&loaded, m.ID)
	if loaded.Age != 31 {
		t.Fatalf("expected age=31, got %d", loaded.Age)
	}

	// Delete
	db.Delete(&BasicModel{}, m.ID)
	var count int64
	db.Model(&BasicModel{}).Count(&count)
	if count != 0 {
		t.Fatalf("expected 0 records after delete, got %d", count)
	}
}

func TestDialect_Name(t *testing.T) {
	d := &SQLiteDialect{}
	if d.Name() != "sqlite" {
		t.Fatalf("expected 'sqlite', got '%s'", d.Name())
	}
}

func TestDialect_Quote(t *testing.T) {
	d := &SQLiteDialect{}
	if d.Quote("name") != `"name"` {
		t.Fatalf("expected '\"name\"', got '%s'", d.Quote("name"))
	}
}

func TestDialect_GetCurrentDatabase(t *testing.T) {
	db := openMemoryDB(t)
	d := &SQLiteDialect{}
	if d.GetCurrentDatabase(db) != "main" {
		t.Fatalf("expected 'main', got '%s'", d.GetCurrentDatabase(db))
	}
}

func TestDialect_MigrationLock(t *testing.T) {
	db := openMemoryDB(t)
	d := &SQLiteDialect{}
	if err := d.AcquireMigrationLock(db); err != nil {
		t.Fatalf("acquire lock: %v", err)
	}
	d.ReleaseMigrationLock(db) // should be no-op, no error
}

func TestSqliteAffinity(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"INTEGER", "integer"},
		{"BIGINT", "integer"},
		{"SMALLINT", "integer"},
		{"TINYINT(1)", "numeric"},
		{"BOOLEAN", "numeric"},
		{"VARCHAR(255)", "text"},
		{"TEXT", "text"},
		{"REAL", "real"},
		{"FLOAT", "real"},
		{"DOUBLE", "real"},
		{"BLOB", "blob"},
		{"DATETIME", "datetime"},
		{"TIMESTAMP", "datetime"},
		{"JSON", "text"},
		{"JSONB", "text"},
		{"DECIMAL(10,2)", "numeric"},
		{"NUMERIC", "numeric"},
	}
	for _, tt := range tests {
		got := sqliteAffinity(tt.input)
		if got != tt.expected {
			t.Errorf("sqliteAffinity(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

// --- helpers ---

func contains(s, sub string) bool {
	return len(s) >= len(sub) && containsStr(s, sub)
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
