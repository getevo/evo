package types

import (
	"database/sql/driver"
	"fmt"
	"github.com/getevo/json"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type StringArray []string

func (o *StringArray) Scan(src any) error {
	bytes, err := arrayBytes(src)
	if err != nil || bytes == nil {
		*o = nil
		return err
	}
	return json.Unmarshal(bytes, o)
}

func (o StringArray) Value() (driver.Value, error) {
	if len(o) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(o)
	return string(b), err
}

func (StringArray) GormDataType() string {
	return "text"
}

func (StringArray) GormDBDataType(db *gorm.DB, field *schema.Field) string {
	switch db.Dialector.Name() {
	case "sqlite":
		return "JSON"
	case "mysql":
		return "JSON"
	case "postgres":
		return "JSONB"
	}
	return "text"
}

type IntArray []int

func (o *IntArray) Scan(src any) error {
	bytes, err := arrayBytes(src)
	if err != nil || bytes == nil {
		*o = nil
		return err
	}
	return json.Unmarshal(bytes, o)
}

func (o IntArray) Value() (driver.Value, error) {
	if len(o) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(o)
	return string(b), err
}

func (IntArray) GormDataType() string {
	return "text"
}

func (IntArray) GormDBDataType(db *gorm.DB, field *schema.Field) string {
	switch db.Dialector.Name() {
	case "sqlite":
		return "JSON"
	case "mysql":
		return "JSON"
	case "postgres":
		return "JSONB"
	}
	return "text"
}

type Int64Array []int64

func (o *Int64Array) Scan(src any) error {
	bytes, err := arrayBytes(src)
	if err != nil || bytes == nil {
		*o = nil
		return err
	}
	return json.Unmarshal(bytes, o)
}

func (o Int64Array) Value() (driver.Value, error) {
	if len(o) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(o)
	return string(b), err
}

func (Int64Array) GormDataType() string {
	return "text"
}

func (Int64Array) GormDBDataType(db *gorm.DB, field *schema.Field) string {
	switch db.Dialector.Name() {
	case "sqlite":
		return "JSON"
	case "mysql":
		return "JSON"
	case "postgres":
		return "JSONB"
	}
	return "text"
}

// arrayBytes converts a driver value to JSON bytes. NULL returns nil bytes.
func arrayBytes(src any) ([]byte, error) {
	switch v := src.(type) {
	case nil:
		return nil, nil
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	}
	return nil, fmt.Errorf("src value cannot cast to []byte")
}
