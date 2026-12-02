package types

import (
	"reflect"
	"testing"

	gsqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type arrayRow struct {
	ID      uint `gorm:"primaryKey"`
	Strings StringArray
	Ints    IntArray
	Int64s  Int64Array
}

func openArrayDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(gsqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return db
}

func TestArrays_RoundTripSQLite(t *testing.T) {
	db := openArrayDB(t)
	if err := db.Exec(`CREATE TABLE array_rows (id INTEGER PRIMARY KEY, strings JSON NOT NULL, ints JSON NOT NULL, int64s JSON NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}

	full := arrayRow{ID: 1, Strings: StringArray{"a", "b"}, Ints: IntArray{1, 2}, Int64s: Int64Array{3, 4}}
	empty := arrayRow{ID: 2}
	for _, r := range []arrayRow{full, empty} {
		if err := db.Create(&r).Error; err != nil {
			t.Fatalf("insert %d: %v", r.ID, err)
		}
	}

	var got arrayRow
	if err := db.First(&got, 1).Error; err != nil {
		t.Fatalf("read full: %v", err)
	}
	if !reflect.DeepEqual(got, full) {
		t.Fatalf("got %+v, want %+v", got, full)
	}

	got = arrayRow{}
	if err := db.First(&got, 2).Error; err != nil {
		t.Fatalf("read empty: %v", err)
	}
	if len(got.Strings) != 0 || len(got.Ints) != 0 || len(got.Int64s) != 0 {
		t.Fatalf("expected empty arrays, got %+v", got)
	}
}

func TestArrays_ScanNilAndString(t *testing.T) {
	s := StringArray{"x"}
	if err := s.Scan(nil); err != nil || s != nil {
		t.Fatalf("StringArray.Scan(nil) = %v, %v", s, err)
	}
	if err := s.Scan(`["a"]`); err != nil || len(s) != 1 || s[0] != "a" {
		t.Fatalf("StringArray.Scan(string) = %v, %v", s, err)
	}
	i := IntArray{1}
	if err := i.Scan(nil); err != nil || i != nil {
		t.Fatalf("IntArray.Scan(nil) = %v, %v", i, err)
	}
	i64 := Int64Array{1}
	if err := i64.Scan(nil); err != nil || i64 != nil {
		t.Fatalf("Int64Array.Scan(nil) = %v, %v", i64, err)
	}
	if v, _ := (StringArray{}).Value(); v != "[]" {
		t.Fatalf("empty StringArray.Value() = %v, want []", v)
	}
	if v, _ := (IntArray(nil)).Value(); v != "[]" {
		t.Fatalf("nil IntArray.Value() = %v, want []", v)
	}
	if v, _ := (Int64Array{}).Value(); v != "[]" {
		t.Fatalf("empty Int64Array.Value() = %v, want []", v)
	}
}

func TestJSONTypes_ScanNULL(t *testing.T) {
	db := openArrayDB(t)

	var jt JSONType[map[string]int]
	if err := db.Raw("SELECT NULL").Row().Scan(&jt); err != nil {
		t.Fatalf("JSONType scan NULL: %v", err)
	}
	var js JSONSlice[int]
	if err := db.Raw("SELECT NULL").Row().Scan(&js); err != nil {
		t.Fatalf("JSONSlice scan NULL: %v", err)
	}
	if js != nil {
		t.Fatalf("JSONSlice from NULL = %v, want nil", js)
	}
}
