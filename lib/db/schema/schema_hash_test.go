package schema

import (
	"testing"

	gsqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gsqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return db
}

func hashOf(t *testing.T, db *gorm.DB, models ...any) string {
	t.Helper()
	saved := migrations
	defer func() { migrations = saved }()
	migrations = models
	return ComputeSchemaHash(db)
}

type hashBase struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100"`
}

func (hashBase) TableName() string { return "hash_t" }

type hashIndexed struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100;index:idx_a_name"`
}

func (hashIndexed) TableName() string { return "hash_t" }

type hashUnique struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100;unique"`
}

func (hashUnique) TableName() string { return "hash_t" }

type hashFK struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100;fk:users.name"`
}

func (hashFK) TableName() string { return "hash_t" }

type hashComment struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100;comment:the name"`
}

func (hashComment) TableName() string { return "hash_t" }

type hashEngine struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100"`
}

func (hashEngine) TableName() string   { return "hash_t" }
func (hashEngine) TableEngine() string { return "MyISAM" }

type hashMigrated struct {
	ID   uint   `gorm:"primaryKey"`
	Name string `gorm:"size:100"`
}

func (hashMigrated) TableName() string { return "hash_t" }
func (hashMigrated) Migration(string) []Migration {
	return []Migration{{Version: "1.0.0", Query: "UPDATE hash_t SET name = 'x'"}}
}

func TestComputeSchemaHash_CoversNonColumnChanges(t *testing.T) {
	db := openTestDB(t)
	base := hashOf(t, db, &hashBase{})
	if base != hashOf(t, db, &hashBase{}) {
		t.Fatal("hash is not deterministic")
	}
	cases := map[string]any{
		"index":     &hashIndexed{},
		"unique":    &hashUnique{},
		"fk":        &hashFK{},
		"comment":   &hashComment{},
		"engine":    &hashEngine{},
		"migration": &hashMigrated{},
	}
	for name, m := range cases {
		if got := hashOf(t, db, m); got == base {
			t.Errorf("%s change did not change the schema hash", name)
		}
	}
}

// fakeDialect returns a fixed FK list; other methods are never called.
type fakeDialect struct {
	Dialect
	constraints []JoinConstraint
}

func (f fakeDialect) GetCurrentDatabase(*gorm.DB) string { return "fake_db" }
func (f fakeDialect) GetJoinConstraints(*gorm.DB, string) []JoinConstraint {
	return f.constraints
}

type joinPost struct {
	ID       uint `gorm:"primaryKey"`
	AuthorID uint
}

func (joinPost) TableName() string { return "posts" }

type joinTag struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

func (joinTag) TableName() string { return "tags" }

func TestUseModel_JoinsOnlyOwnTableFKs(t *testing.T) {
	db := openTestDB(t)
	ResetMigrations()
	InvalidateJoinConstraintsCache()
	saved := GetDialect()
	SetDialect(fakeDialect{constraints: []JoinConstraint{
		{Table: "posts", Column: "author_id", ReferencedTable: "users", ReferencedColumn: "id"},
	}})
	defer func() {
		SetDialect(saved)
		ResetMigrations()
		InvalidateJoinConstraintsCache()
	}()

	UseModel(db, joinPost{}, joinTag{})

	post := Find("posts")
	if v := post.Joins["users"]; len(v) != 2 || v[0] != "author_id" || v[1] != "id" {
		t.Fatalf("posts.Joins[users] = %v, want [author_id id]", v)
	}
	tag := Find("tags")
	if v, ok := tag.Joins["users"]; ok {
		t.Fatalf("tags got FK from another table: Joins[users] = %v", v)
	}
}
