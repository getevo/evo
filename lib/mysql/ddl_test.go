package mysql

import (
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// offlineDB returns a GORM handle that never touches the network, so the DDL
// generator can be tested without a server.
func offlineDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "u:p@tcp(127.0.0.1:1)/x",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return db
}

func localTable(t *testing.T, model any) ddlTable {
	t.Helper()
	stmt := offlineDB(t).Model(model).Statement
	if err := stmt.Parse(model); err != nil {
		t.Fatalf("parse: %v", err)
	}
	return fromStatementToTable(stmt)
}

func withEngine(t *testing.T, name string) {
	t.Helper()
	old := engine
	engine = name
	t.Cleanup(func() { engine = old })
}

func executable(queries []string) []string {
	var out []string
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q != "" && !strings.HasPrefix(q, "--") {
			out = append(out, q)
		}
	}
	return out
}

type typeModel struct {
	ID      uint64  `gorm:"column:id;primaryKey;autoIncrement"`
	Count   uint32  `gorm:"column:count"`
	Small   int8    `gorm:"column:small"`
	Price   float64 `gorm:"column:price;precision:10;scale:2;default:0"`
	Custom  uint32  `gorm:"column:custom;type:mediumint unsigned"`
	Signed  int     `gorm:"column:signed"`
	Enabled bool    `gorm:"column:enabled;default:false"`
}

func (typeModel) TableName() string { return "type_model" }

func TestColumnTypesKeepUnsignedAndFullTag(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &typeModel{})
	want := map[string]string{
		"id":     "bigint unsigned",
		"count":  "int unsigned",
		"price":  "decimal(10,2)",
		"custom": "mediumint unsigned",
		"signed": "bigint(20)",
	}
	for name, typ := range want {
		col := tb.Columns.Find(name)
		if col == nil {
			t.Fatalf("column %s missing", name)
		}
		if col.Type != typ {
			t.Errorf("column %s: type %q, want %q", name, col.Type, typ)
		}
	}
}

// remoteFrom builds a remote table that mirrors what the server reports.
func remoteFrom(name string, cols ...remoteColumn) remoteTable {
	r := remoteTable{Table: name, Engine: "InnoDB", Charset: "utf8mb4", Collation: "utf8mb4_unicode_ci"}
	for i := range cols {
		cols[i].Table = name
		if cols[i].Nullable == "" {
			cols[i].Nullable = "NO"
		}
		if cols[i].ColumnKey == "PRI" {
			r.PrimaryKey = append(r.PrimaryKey, cols[i])
		}
	}
	r.Columns = cols
	return r
}

func strp(s string) *string { return &s }

func typeModelRemote(intType, bigType, bigUnsigned, smallType, mediumType, priceDefault string) remoteTable {
	return remoteFrom("type_model",
		remoteColumn{Name: "id", ColumnType: bigUnsigned, ColumnKey: "PRI", Extra: "auto_increment"},
		remoteColumn{Name: "count", ColumnType: intType + " unsigned"},
		remoteColumn{Name: "small", ColumnType: smallType},
		remoteColumn{Name: "price", ColumnType: "decimal(10,2)", ColumnDefault: strp(priceDefault)},
		remoteColumn{Name: "custom", ColumnType: mediumType},
		remoteColumn{Name: "signed", ColumnType: bigType},
		remoteColumn{Name: "enabled", ColumnType: "tinyint(1)", ColumnDefault: strp("0")},
	)
}

func TestDiffEmptyOnMySQL8Types(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &typeModel{})
	q := executable(getDiff(tb, typeModelRemote("int", "bigint", "bigint unsigned", "tinyint", "mediumint unsigned", "0.00")))
	if len(q) != 0 {
		t.Fatalf("expected empty diff, got:\n%s", strings.Join(q, "\n"))
	}
}

func TestDiffEmptyOnMariaDBTypes(t *testing.T) {
	withEngine(t, "mariadb")
	tb := localTable(t, &typeModel{})
	q := executable(getDiff(tb, typeModelRemote("int(10)", "bigint(20)", "bigint(20) unsigned", "tinyint(4)", "mediumint(8) unsigned", "0.00")))
	if len(q) != 0 {
		t.Fatalf("expected empty diff, got:\n%s", strings.Join(q, "\n"))
	}
}

func TestDiffNeverChangesSignedness(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &typeModel{})
	// An old evo created the uint64 id as signed bigint; the model now says unsigned.
	remote := typeModelRemote("int", "bigint", "bigint", "tinyint", "mediumint unsigned", "0")
	q := executable(getDiff(tb, remote))
	if len(q) != 0 {
		t.Fatalf("signedness alone must not trigger a MODIFY, got:\n%s", strings.Join(q, "\n"))
	}

	// A MODIFY for another reason must keep the remote signedness.
	tb.Columns.Find("id").Comment = "changed"
	q = executable(getDiff(tb, remote))
	if len(q) != 1 || !strings.Contains(q[0], "MODIFY COLUMN `id` bigint ") || strings.Contains(q[0], "unsigned") {
		t.Fatalf("unexpected MODIFY: %v", q)
	}
}

type ftModel struct {
	ID    uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Title string `gorm:"column:title;size:200;fulltext"`
	Body  string `gorm:"column:body;type:text;fulltext"`
	Tag   string `gorm:"column:tag;size:50;index:ft_tag,class:FULLTEXT"`
}

func (ftModel) TableName() string { return "ft_model" }

func TestFullTextColumnTagIsRegistered(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &ftModel{})
	idx := tb.Index.Find("title")
	if idx == nil || !idx.FullText || strings.Join(idx.Columns.Keys(), ",") != "title,body" {
		t.Fatalf("fulltext column tag not registered as one index: %+v", tb.Index)
	}

	create := strings.Join(getCreateQuery(tb), "\n")
	if strings.Count(create, "FULLTEXT") != 2 {
		t.Fatalf("expected exactly two FULLTEXT indexes in:\n%s", create)
	}

	// A table that already has both indexes must produce no diff.
	remote := remoteFrom("ft_model",
		remoteColumn{Name: "id", ColumnType: "bigint unsigned", ColumnKey: "PRI", Extra: "auto_increment"},
		remoteColumn{Name: "title", ColumnType: "varchar(200)"},
		remoteColumn{Name: "body", ColumnType: "text"},
		remoteColumn{Name: "tag", ColumnType: "varchar(50)"},
	)
	remote.Indexes = remoteIndexes{
		{Name: "title", FullText: true, Columns: remoteColumns{remote.Columns[1], remote.Columns[2]}},
		{Name: "ft_tag", FullText: true, Columns: remoteColumns{remote.Columns[3]}},
	}
	if q := executable(getDiff(tb, remote)); len(q) != 0 {
		t.Fatalf("expected empty diff, got:\n%s", strings.Join(q, "\n"))
	}

	// Missing index: must be created as FULLTEXT.
	remote.Indexes = remote.Indexes[:1]
	q := executable(getDiff(tb, remote))
	if len(q) != 1 || q[0] != "CREATE FULLTEXT INDEX `ft_tag` ON `ft_model` (`tag`);" {
		t.Fatalf("unexpected: %v", q)
	}

	// A plain index with the right name must be rebuilt as FULLTEXT.
	remote.Indexes = append(remote.Indexes, remoteIndex{Name: "ft_tag", Columns: remoteColumns{remote.Columns[3]}})
	q = executable(getDiff(tb, remote))
	if len(q) != 2 || q[1] != "CREATE FULLTEXT INDEX `ft_tag` ON `ft_model` (`tag`);" {
		t.Fatalf("unexpected: %v", q)
	}
}

type fkParent struct {
	ID uint `gorm:"column:id;primaryKey;autoIncrement"`
}

func (fkParent) TableName() string { return "fk_parent" }

type fkChild struct {
	ID       uint `gorm:"column:id;primaryKey;autoIncrement"`
	ParentID uint `gorm:"column:parent_id;fk:fk_parent"`
}

func (fkChild) TableName() string { return "fk_child" }

func TestFKShorthandFallsBackToLocalModel(t *testing.T) {
	withEngine(t, "mysql")
	parent := localTable(t, &fkParent{})
	child := localTable(t, &fkChild{})
	locals := map[string]ddlTable{parent.Name: parent, child.Name: child}
	q := executable(getConstraintsQuery(child, nil, nil, locals))
	if len(q) != 1 || !strings.Contains(q[0], "REFERENCES `fk_parent`(`id`)") {
		t.Fatalf("expected FK to fk_parent.id, got %v", q)
	}
}

type charsetModel struct {
	ID   uint   `gorm:"column:id;primaryKey;autoIncrement"`
	Name string `gorm:"column:name;size:20;charset:latin1;collate:latin1_bin;default:x;comment:hi"`
}

func (charsetModel) TableName() string { return "charset_model" }

func TestFieldQueryCharsetAfterType(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &charsetModel{})
	got := getFieldQuery(tb.Columns.Find("name"))
	want := "`name` varchar(20) CHARACTER SET latin1 COLLATE latin1_bin DEFAULT \"x\" COMMENT \"hi\" NOT NULL"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestEngineChangeQuotesOnce(t *testing.T) {
	withEngine(t, "mysql")
	tb := localTable(t, &fkParent{})
	remote := remoteFrom("fk_parent", remoteColumn{Name: "id", ColumnType: "bigint unsigned", ColumnKey: "PRI", Extra: "auto_increment"})
	remote.Engine = "MyISAM"
	q := executable(getDiff(tb, remote))
	if len(q) != 1 || q[0] != "ALTER TABLE `fk_parent` ENGINE=INNODB;" {
		t.Fatalf("unexpected: %v", q)
	}
}
