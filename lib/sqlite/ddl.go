package sqlite

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/getevo/evo/v2/lib/args"
	"github.com/getevo/evo/v2/lib/db/schema"
	"github.com/getevo/evo/v2/lib/log"
	"gorm.io/gorm"
)

// generateMigration performs the full SQLite migration generation:
// introspection + diff/create for all models.
func generateMigration(db *gorm.DB, database string, stmts []*gorm.Statement, models []any) schema.MigrationResult {
	var result schema.MigrationResult
	result.TableExists = make(map[string]bool)

	// Introspect remote schema: get all tables from sqlite_master
	var is sqRemoteTables
	if database != "" {
		db.Raw(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&is)
	}

	// Introspect columns and indexes for each table
	for idx := range is {
		var cols sqRemoteColumns
		db.Raw(fmt.Sprintf(`PRAGMA table_info("%s")`, is[idx].Name)).Scan(&cols)
		is[idx].Columns = cols
		for ci := range cols {
			if cols[ci].PK > 0 {
				is[idx].PrimaryKey = append(is[idx].PrimaryKey, cols[ci])
			}
		}

		// Introspect indexes
		type indexListItem struct {
			Name   string `gorm:"column:name"`
			Unique bool   `gorm:"column:unique"`
		}
		var idxList []indexListItem
		db.Raw(fmt.Sprintf(`PRAGMA index_list("%s")`, is[idx].Name)).Scan(&idxList)

		for _, item := range idxList {
			// Skip auto-generated indexes (e.g. sqlite_autoindex_*)
			if strings.HasPrefix(item.Name, "sqlite_autoindex_") {
				continue
			}
			var idxCols []struct {
				Name string `gorm:"column:name"`
			}
			db.Raw(fmt.Sprintf(`PRAGMA index_info("%s")`, item.Name)).Scan(&idxCols)
			var ri = sqRemoteIndex{
				Name:   item.Name,
				Table:  is[idx].Name,
				Unique: item.Unique,
			}
			for _, ic := range idxCols {
				col := is[idx].Columns.GetColumn(ic.Name)
				if col != nil {
					ri.Columns = append(ri.Columns, *col)
				}
			}
			is[idx].Indexes = append(is[idx].Indexes, ri)
		}
	}

	// Mark which tables exist
	for _, t := range is {
		result.TableExists[t.Name] = true
	}

	// Generate DDL for each model
	for idx, stmt := range stmts {
		if stmt.Schema == nil {
			continue
		}

		if obj, ok := stmt.Model.(interface{ TableName() string }); ok {
			if strings.HasPrefix(obj.TableName(), "information_schema.") {
				continue
			}
		}

		local := fromStatementToTable(stmt)
		tbl := is.GetTable(stmt.Schema.Table)

		var q []string
		if tbl != nil {
			_ = models[idx] // keep parity with other drivers
			q = getDiff(local, *tbl)
		} else {
			q = getCreateQuery(local)
		}

		result.Tail = append(result.Tail, getConstraintsQuery(local, is)...)
		if len(q) > 0 {
			result.Queries = append(result.Queries, "\r\n\r\n-- Migrate Model: "+stmt.Schema.ModelType.PkgPath()+"."+stmt.Schema.ModelType.Name()+"("+stmt.Schema.Table+")")
			result.Queries = append(result.Queries, q...)
		}
	}

	return result
}

// fromStatementToTable converts a GORM statement into a sqDdlTable for DDL generation.
func fromStatementToTable(stmt *gorm.Statement) sqDdlTable {
	var t = sqDdlTable{
		Name: stmt.Table,
	}

	for _, field := range stmt.Schema.Fields {
		if field.IgnoreMigration || field.DBName == "" {
			continue
		}

		var datatype = stmt.Dialector.DataTypeOf(field)
		// Strip SQLite constraints from GORM's output, keeping multi-word types
		datatype = stripTypeKeywords(datatype)

		// Apply SQLite type affinity mapping
		datatype = sqliteAffinity(datatype)

		var column = schema.Column{
			Name:          field.DBName,
			Type:          datatype,
			Size:          field.Size,
			Scale:         field.Scale,
			Precision:     field.Precision,
			Default:       field.DefaultValue,
			AutoIncrement: field.AutoIncrement,
			Comment:       field.Comment,
			PrimaryKey:    field.PrimaryKey,
			Unique:        field.Unique,
		}

		// Normalize bool defaults
		if field.FieldType.Kind() == reflect.Bool {
			if column.Default == "false" {
				column.Default = "0"
			} else if column.Default == "true" {
				column.Default = "1"
			}
		}

		// Fix: if the Go type is string but GORM gives a numeric type, use text
		if (column.Type == "integer" || column.Type == "real") && field.FieldType.Kind() == reflect.String {
			column.Type = "text"
		}

		if v, ok := field.TagSettings["FK"]; ok {
			column.ForeignKey = v
		}
		if v, ok := field.TagSettings["FK_ON_DELETE"]; ok {
			column.OnDelete = v
		}
		if v, ok := field.TagSettings["FK_ON_UPDATE"]; ok {
			column.FKOnUpdate = v
		}

		var nullable = false
		if _, ok := field.TagSettings["NULLABLE"]; ok {
			nullable = true
		}
		if field.FieldType.Kind() == reflect.Ptr || nullable {
			if _, ok := field.TagSettings["NOT NULL"]; !ok {
				column.Nullable = true
				if column.Default == "" {
					column.Default = "NULL"
				}
			}
		}

		// For non-nullable datetime/timestamp columns without a default, use CURRENT_TIMESTAMP
		if (strings.ToLower(column.Type) == "datetime" || strings.ToLower(column.Type) == "timestamp") && column.Default == "" && !column.Nullable {
			column.Default = "CURRENT_TIMESTAMP"
		}

		// Normalize CURRENT_TIMESTAMP() to CURRENT_TIMESTAMP
		if strings.EqualFold(column.Default, "CURRENT_TIMESTAMP()") {
			column.Default = "CURRENT_TIMESTAMP"
		}

		if column.Unique {
			t.Index = append(t.Index, schema.Index{
				Name:    schema.SafeIndexName("idx_unique_"+t.Name+"_"+column.Name, 64),
				Unique:  true,
				Columns: schema.Columns{column},
			})
		}

		var r = field.IndirectFieldType
		for r.Kind() == reflect.Ptr {
			r = r.Elem()
		}
		var ref = reflect.New(r)
		if obj, ok := ref.Interface().(interface{ ColumnDefinition(column *schema.Column) }); ok {
			obj.ColumnDefinition(&column)
		} else if obj, ok := ref.Elem().Interface().(interface{ ColumnDefinition(column *schema.Column) }); ok {
			obj.ColumnDefinition(&column)
		}

		column.Default = schema.TrimQuotes(column.Default)
		t.Columns = append(t.Columns, column)
		if field.PrimaryKey {
			t.PrimaryKey = append(t.PrimaryKey, column)
		}
	}

	for _, index := range stmt.Schema.ParseIndexes() {
		var idx = schema.Index{
			Name:   schema.SafeIndexName(index.Name, 64),
			Unique: index.Class == "UNIQUE",
		}
		var skip bool
		for _, opt := range index.Fields {
			col := t.Columns.Find(opt.DBName)
			if col == nil {
				skip = true
				break
			}
			idx.Columns = append(idx.Columns, *col)
		}
		if skip {
			continue
		}
		t.Index = append(t.Index, idx)
	}

	return t
}

// getCreateQuery generates CREATE TABLE DDL for a new SQLite table.
func getCreateQuery(t sqDdlTable) []string {
	var queries []string
	var query = `CREATE TABLE IF NOT EXISTS ` + quote(t.Name) + `(`
	var primaryKeys []string

	// Detect single-column INTEGER PRIMARY KEY AUTOINCREMENT pattern.
	// In SQLite, AUTOINCREMENT is only allowed on "INTEGER PRIMARY KEY" inline,
	// not as a separate PRIMARY KEY clause.
	singleAutoIncrPK := len(t.PrimaryKey) == 1 && t.PrimaryKey[0].AutoIncrement

	for idx := range t.Columns {
		var field = t.Columns[idx]
		query += "\r\n\t"
		if field.PrimaryKey {
			field.Nullable = false
			if singleAutoIncrPK && field.AutoIncrement {
				// Emit inline: "id" INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT
				query += quote(field.Name) + " integer NOT NULL PRIMARY KEY AUTOINCREMENT"
			} else {
				primaryKeys = append(primaryKeys, quote(field.Name))
				query += getFieldQuery(&field)
			}
		} else {
			query += getFieldQuery(&field)
		}
		if idx < len(t.Columns)-1 {
			query += ","
		}
	}

	if len(primaryKeys) > 0 {
		query += ","
		query += "\r\n\t" + "PRIMARY KEY (" + strings.Join(primaryKeys, ",") + ")"
	}

	query += "\r\n);"
	queries = append(queries, query)

	// Create indexes
	for _, index := range t.Index {
		queries = append(queries, createIndexSQL(index, t.Name))
	}

	return queries
}

// getFieldQuery generates the column definition SQL for a field.
// Note: AUTOINCREMENT is NOT emitted here; it's handled by getCreateQuery
// via the inline "INTEGER PRIMARY KEY AUTOINCREMENT" pattern.
func getFieldQuery(field *schema.Column) string {
	var query = quote(field.Name)
	query += " " + field.Type

	if field.Default != "" {
		var v = field.Default
		var needQuote = true
		for _, fns := range schema.InternalFunctions {
			if slices.Contains(fns, field.Default) {
				needQuote = false
				break
			}
		}
		if v == "NULL" || v == "null" {
			needQuote = false
		}
		if needQuote {
			v = "'" + strings.ReplaceAll(v, "'", "''") + "'"
		}
		query += " DEFAULT " + v
	}

	if field.Nullable {
		query += " NULL"
	} else {
		query += " NOT NULL"
	}

	return query
}

// getDiff generates ALTER TABLE statements by comparing local and remote SQLite tables.
func getDiff(local sqDdlTable, remote sqRemoteTable) []string {
	var queries []string

	for idx := range local.Columns {
		var field = local.Columns[idx]
		if field.PrimaryKey {
			field.Nullable = false
		}

		r := remote.Columns.GetColumn(field.Name)
		if r == nil {
			// Column does not exist — ADD COLUMN
			queries = append(queries, fmt.Sprintf("-- column %s does not exist", field.Name))
			addQuery := getFieldQuery(&field)
			// A NOT NULL column needs a constant default to fill the existing rows
			if needsAddColumnDefault(field) {
				var f = field
				f.Default = ""
				addQuery = getFieldQuery(&f) + " DEFAULT " + addColumnDefault(field.Type)
			}
			queries = append(queries, "ALTER TABLE "+quote(local.Name)+" ADD COLUMN "+addQuery+";")
		} else {
			// SQLite cannot MODIFY COLUMN — emit comments for type changes
			localType := normalizeType(field.Type)
			remoteType := normalizeType(r.Type)
			if localType != remoteType {
				queries = append(queries, fmt.Sprintf("-- column %s type does not match. new:%s old:%s (SQLite cannot ALTER COLUMN type)", field.Name, localType, remoteType))
			}

			// Check default mismatch
			localDefault := normalizeDefault(field.Default)
			remoteDefault := normalizeDefault(getString(r.DefaultValue))
			if localDefault != remoteDefault {
				var skip = false
				for _, fns := range schema.InternalFunctions {
					if slices.Contains(fns, field.Default) && slices.Contains(fns, getString(r.DefaultValue)) {
						skip = true
					}
				}
				// The default given to fill the rows when the column was added
				if needsAddColumnDefault(field) && remoteDefault == normalizeDefault(addColumnDefault(field.Type)) {
					skip = true
				}
				if !skip && !(field.Default == "NULL" && r.DefaultValue == nil) {
					queries = append(queries, fmt.Sprintf("-- column %s default value does not match. new:%s old:%s (SQLite cannot ALTER COLUMN default)", field.Name, field.Default, getString(r.DefaultValue)))
				}
			}

			// Check nullable mismatch
			if field.Nullable != !r.NotNull {
				queries = append(queries, fmt.Sprintf("-- column %s nullable does not match. new:%t old:%t (SQLite cannot ALTER COLUMN nullable)", field.Name, field.Nullable, !r.NotNull))
			}
		}
	}

	// Check for columns to drop (strict mode)
	if args.Exists("--strict") {
		for _, column := range remote.Columns {
			var found = false
			for _, lc := range local.Columns {
				if lc.Name == column.Name {
					found = true
					break
				}
			}
			if !found {
				queries = append(queries, fmt.Sprintf("-- column %s does not exist on schema (SQLite cannot DROP COLUMN in all versions)", column.Name))
			}
		}
	}

	// Index handling
	for _, index := range local.Index {
		r := remote.Indexes.Find(index.Name)
		if r == nil {
			queries = append(queries, "-- append not existing index")
			queries = append(queries, createIndexSQL(index, local.Name))
		} else {
			var changed = false
			if r.Unique != index.Unique {
				changed = true
				queries = append(queries, fmt.Sprintf("-- index unique flag not match. new:%t old:%t", index.Unique, r.Unique))
			}
			if len(r.Columns) != len(index.Columns) {
				queries = append(queries, "-- index columns does not match")
				changed = true
			} else {
				for i, n := range index.Columns {
					if n.Name != r.Columns[i].Name {
						queries = append(queries, "-- index columns does not match")
						changed = true
						break
					}
				}
			}
			if changed {
				queries = append(queries, fmt.Sprintf(`DROP INDEX IF EXISTS %s;`, quote(index.Name)))
				queries = append(queries, createIndexSQL(index, local.Name))
			}
		}
	}

	// Drop removed indexes
	for _, index := range remote.Indexes {
		if local.Index.Find(index.Name) == nil {
			if !strings.HasPrefix(strings.ToLower(index.Name), "fk_") {
				queries = append(queries, "-- drop unnecessary index")
				queries = append(queries, fmt.Sprintf(`DROP INDEX IF EXISTS %s;`, quote(index.Name)))
			}
		}
	}

	return queries
}

// getConstraintsQuery generates comments for FK constraints on existing tables.
// SQLite cannot add FK via ALTER TABLE; they must be inline in CREATE TABLE.
func getConstraintsQuery(local sqDdlTable, is sqRemoteTables) []string {
	var queries []string
	for idx := range local.Columns {
		field := local.Columns[idx]
		if field.ForeignKey == "" {
			continue
		}

		var referencedTable string
		var referencedCol string
		chunks := strings.Split(field.ForeignKey, ".")

		if len(chunks) == 1 {
			tb := is.GetTable(chunks[0])
			if tb != nil && len(tb.PrimaryKey) > 0 {
				referencedTable = tb.Name
				referencedCol = tb.PrimaryKey[0].Name
			}
		} else if len(chunks) == 2 {
			referencedTable = chunks[0]
			referencedCol = chunks[1]
		}

		if referencedTable == "" || referencedCol == "" {
			log.Warning("foreign key target table not found, skipping constraint", "table", local.Name, "field", field.Name, "references", field.ForeignKey)
			continue
		}

		// SQLite cannot add FK constraints via ALTER TABLE — emit as comment
		onDelete := "CASCADE"
		if field.OnDelete != "" {
			onDelete = field.OnDelete
		}
		onUpdate := "CASCADE"
		if field.FKOnUpdate != "" {
			onUpdate = field.FKOnUpdate
		}
		queries = append(queries, fmt.Sprintf("-- SQLite FK: %s.%s REFERENCES %s(%s) ON DELETE %s ON UPDATE %s (must be inline in CREATE TABLE)",
			local.Name, field.Name, referencedTable, referencedCol, onDelete, onUpdate))
	}
	return queries
}

// --- SQLite-specific helpers ---

func quote(name string) string {
	return `"` + name + `"`
}

// createIndexSQL generates CREATE INDEX SQL for an index.
func createIndexSQL(index schema.Index, tableName string) string {
	q := "CREATE "
	if index.Unique {
		q += "UNIQUE "
	}
	var keys []string
	for _, c := range index.Columns {
		keys = append(keys, quote(c.Name))
	}
	q += fmt.Sprintf(`INDEX %s ON %s (%s);`, quote(index.Name), quote(tableName), strings.Join(keys, ","))
	return q
}

// sqliteAffinity maps GORM data types to SQLite type affinities.
func sqliteAffinity(t string) string {
	lower := strings.ToLower(t)
	switch {
	case lower == "boolean", lower == "bool", lower == "tinyint(1)":
		return "numeric"
	case strings.Contains(lower, "int"):
		return "integer"
	case strings.Contains(lower, "char"), strings.Contains(lower, "clob"), lower == "text",
		strings.Contains(lower, "enum"), lower == "json", lower == "jsonb", lower == "uuid":
		return "text"
	case lower == "blob", lower == "":
		return "blob"
	case strings.Contains(lower, "real"), strings.Contains(lower, "floa"), strings.Contains(lower, "doub"):
		return "real"
	case strings.Contains(lower, "decimal"), strings.Contains(lower, "numeric"):
		return "numeric"
	case strings.Contains(lower, "date"), strings.Contains(lower, "time"), lower == "timestamp":
		return "datetime"
	default:
		return "text"
	}
}

// normalizeType normalizes SQLite type names for comparison.
func normalizeType(t string) string {
	return strings.ToLower(strings.TrimSpace(t))
}

// normalizeDefault normalizes default values for comparison.
func normalizeDefault(d string) string {
	d = strings.TrimSpace(d)
	d = schema.TrimQuotes(d)
	d = strings.ToLower(d)
	switch d {
	case "current_timestamp", "current_timestamp()", "now()":
		return "current_timestamp"
	case "null", "":
		return ""
	case "1", "true", "'true'":
		return "1"
	case "0", "false", "'false'":
		return "0"
	}
	return d
}

func getString(v *string) string {
	if v == nil {
		return ""
	}
	return schema.TrimQuotes(*v)
}

// typeKeywords are words that can follow a column type in the type a
// dialector reports or a type tag holds, but are not part of the type itself.
var typeKeywords = []string{" primary key", " not null", " null", " default ", " unique", " auto_increment", " autoincrement"}

// stripTypeKeywords cuts a column type at the first known trailing keyword,
// keeping multi-word types such as "unsigned big int" whole.
func stripTypeKeywords(t string) string {
	t = strings.TrimSpace(t)
	lower := strings.ToLower(t)
	cut := len(t)
	for _, kw := range typeKeywords {
		if i := strings.Index(lower, kw); i >= 0 && i < cut {
			cut = i
		}
	}
	return strings.TrimSpace(t[:cut])
}

// needsAddColumnDefault reports whether a column added to an existing table
// needs the constant default of addColumnDefault: SQLite refuses to add a NOT
// NULL column without a default, or with a non-constant one.
func needsAddColumnDefault(field schema.Column) bool {
	return !field.Nullable && !field.AutoIncrement &&
		(field.Default == "" || normalizeDefault(field.Default) == "current_timestamp")
}

// addColumnDefault is the SQL default given to a NOT NULL column added to an
// existing table: the zero value of its type, with a fixed zero time in place
// of CURRENT_TIMESTAMP.
func addColumnDefault(colType string) string {
	if d := zeroDefault(colType); d != "CURRENT_TIMESTAMP" {
		return d
	}
	return "'0001-01-01 00:00:00'"
}

// zeroDefault returns the appropriate zero-value default for a SQLite column type.
func zeroDefault(colType string) string {
	t := strings.ToLower(strings.TrimSpace(colType))
	switch t {
	case "text":
		return "''"
	case "integer", "numeric":
		return "0"
	case "real":
		return "0.0"
	case "datetime":
		return "CURRENT_TIMESTAMP"
	default:
		return "''"
	}
}

// findIndexCaseInsensitive does a case-insensitive search in schema.Indexes.
func findIndexCaseInsensitive(indexes schema.Indexes, name string) *schema.Index {
	lower := strings.ToLower(name)
	for idx := range indexes {
		if strings.ToLower(indexes[idx].Name) == lower {
			return &indexes[idx]
		}
	}
	return nil
}

