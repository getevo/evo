package sqlite

import (
	"strings"

	"github.com/getevo/evo/v2/lib/db/schema"
)

// sqRemoteTable represents a table retrieved from sqlite_master.
type sqRemoteTable struct {
	Name       string          `gorm:"column:name"`
	Columns    sqRemoteColumns `gorm:"-"`
	Indexes    sqRemoteIndexes `gorm:"-"`
	PrimaryKey sqRemoteColumns `gorm:"-"`
}

type sqRemoteTables []sqRemoteTable

func (t sqRemoteTables) GetTable(table string) *sqRemoteTable {
	for idx := range t {
		if t[idx].Name == table {
			return &t[idx]
		}
	}
	return nil
}

// sqRemoteColumn represents a column retrieved via PRAGMA table_info.
type sqRemoteColumn struct {
	CID          int     `gorm:"column:cid"`
	Name         string  `gorm:"column:name"`
	Type         string  `gorm:"column:type"`
	NotNull      bool    `gorm:"column:notnull"`
	DefaultValue *string `gorm:"column:dflt_value"`
	PK           int     `gorm:"column:pk"`
}

type sqRemoteColumns []sqRemoteColumn

func (t sqRemoteColumns) GetColumn(column string) *sqRemoteColumn {
	for idx := range t {
		if t[idx].Name == column {
			return &t[idx]
		}
	}
	return nil
}

func (t sqRemoteColumns) Keys() []string {
	var result []string
	for idx := range t {
		result = append(result, t[idx].Name)
	}
	return result
}

// sqRemoteIndex represents an index retrieved via PRAGMA index_list + index_info.
type sqRemoteIndex struct {
	Name    string
	Table   string
	Unique  bool
	Columns sqRemoteColumns
}

type sqRemoteIndexes []sqRemoteIndex

func (list sqRemoteIndexes) Find(name string) *sqRemoteIndex {
	lower := strings.ToLower(name)
	for idx := range list {
		if strings.ToLower(list[idx].Name) == lower {
			return &list[idx]
		}
	}
	return nil
}

// sqForeignKey represents a foreign key from PRAGMA foreign_key_list.
type sqForeignKey struct {
	Table string `gorm:"column:table"`
	From  string `gorm:"column:from"`
	To    string `gorm:"column:to"`
}

// sqDdlTable is the SQLite-private DDL table representation.
type sqDdlTable struct {
	Columns    schema.Columns
	PrimaryKey schema.Columns
	Index      schema.Indexes
	Name       string
}
