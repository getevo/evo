package sqlite

import (
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	dbpkg "github.com/getevo/evo/v2/lib/db"
	"github.com/getevo/evo/v2/lib/db/schema"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func runScript(t *testing.T, db *gorm.DB, models ...any) []string {
	t.Helper()
	resetSchema()
	schema.UseModel(db, models...)
	var executed []string
	for _, q := range schema.GetMigrationScript(db) {
		q = strings.TrimSpace(q)
		if q == "" || strings.HasPrefix(q, "--") {
			continue
		}
		if err := db.Exec(q).Error; err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
		executed = append(executed, q)
	}
	return executed
}

func expectEmptyDiff(t *testing.T, db *gorm.DB, models ...any) {
	t.Helper()
	resetSchema()
	schema.UseModel(db, models...)
	if script := schema.GetMigrationScript(db); len(script) > 0 {
		t.Fatalf("an unchanged model still produces a diff:\n%s", strings.Join(script, "\n"))
	}
}

type fixMultiWordModel struct {
	ID    uint   `gorm:"primaryKey;autoIncrement"`
	Big   int64  `gorm:"column:big;type:unsigned big int"`
	Label string `gorm:"column:label;type:character varying(100)"`
}

func (fixMultiWordModel) TableName() string { return "fix_multiword" }

func TestMultiWordTypeTag(t *testing.T) {
	db := openMemoryDB(t)
	runScript(t, db, fixMultiWordModel{})

	var cols []struct {
		Name string `gorm:"column:name"`
		Type string `gorm:"column:type"`
	}
	db.Raw(`PRAGMA table_info("fix_multiword")`).Scan(&cols)
	for _, c := range cols {
		if c.Name == "big" && !strings.EqualFold(c.Type, "integer") {
			t.Fatalf("big: type %q, want integer", c.Type)
		}
	}
	expectEmptyDiff(t, db, fixMultiWordModel{})
}

type fixAddV1 struct {
	ID uint `gorm:"primaryKey;autoIncrement"`
}

func (fixAddV1) TableName() string { return "fix_add" }

type fixAddV2 struct {
	ID    uint      `gorm:"primaryKey;autoIncrement"`
	Extra string    `gorm:"column:extra"`
	Count int       `gorm:"column:count"`
	Ratio float64   `gorm:"column:ratio"`
	When  time.Time `gorm:"column:when_at"`
}

func (fixAddV2) TableName() string { return "fix_add" }

func TestAddNotNullColumns(t *testing.T) {
	db := openMemoryDB(t)
	runScript(t, db, fixAddV1{})
	db.Exec(`INSERT INTO "fix_add" DEFAULT VALUES`)

	runScript(t, db, fixAddV2{})
	expectEmptyDiff(t, db, fixAddV2{})
}

type fixPoolModel struct {
	ID   uint   `gorm:"primaryKey;autoIncrement"`
	Name string `gorm:"column:name"`
}

func (fixPoolModel) TableName() string { return "fix_pool" }

func TestDriverMemoryDatabaseSharedAcrossPool(t *testing.T) {
	db, err := Driver{}.Open(dbpkg.DriverConfig{}, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&fixPoolModel{}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				var n int64
				if err := db.Raw(`SELECT count(*) FROM "fix_pool"`).Scan(&n).Error; err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("query on another pooled connection: %v", err)
	}

	var fk int
	db.Raw(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}
}

func TestDriverFileForeignKeysOnEveryConnection(t *testing.T) {
	db, err := Driver{}.Open(dbpkg.DriverConfig{Server: t.TempDir() + "/fk.db"}, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	c1, err := sqlDB.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := sqlDB.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	for _, c := range []*sql.Conn{c1, c2} {
		var fk int
		if err := c.QueryRowContext(t.Context(), `PRAGMA foreign_keys`).Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if fk != 1 {
			t.Fatalf("foreign_keys = %d on a pooled connection, want 1", fk)
		}
	}
}
