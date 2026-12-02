package pgsql

import (
	"reflect"
	"strings"

	"github.com/getevo/evo/v2/lib/db/schema"
	"gorm.io/gorm"
)

// generateMigration generates migration DDL by comparing local models with remote schema.
func (p *PGDialect) generateMigration(db *gorm.DB, database string, stmts []*gorm.Statement, models []any) schema.MigrationResult {
	var result schema.MigrationResult
	result.TableExists = make(map[string]bool)

	// Introspect remote schema
	is := p.introspectTables(db, database)
	columns := p.introspectColumns(db, database)
	constraints := p.introspectConstraints(db)

	// Assemble columns into tables
	p.assembleColumns(columns, is)

	// Assemble indexes
	p.introspectIndexes(db, database, is)
	p.introspectTriggers(db, is)

	// Mark which tables exist
	for _, t := range is {
		result.TableExists[t.Table] = true
	}

	// Each run starts with no trigger function emitted: a function emitted by
	// an earlier dry run was never executed.
	p.triggerFuncExists = make(map[string]bool)

	// Build every local table first, so that an fk:table shorthand can resolve
	// a table that does not exist yet from its model.
	var locals = make([]*pgDdlTable, len(stmts))
	var localByName = map[string]*pgDdlTable{}
	for idx, stmt := range stmts {
		if stmt.Schema == nil {
			continue
		}
		if obj, ok := stmt.Model.(interface{ TableName() string }); ok {
			if strings.HasPrefix(obj.TableName(), "information_schema.") {
				continue
			}
		}
		local := p.fromStatementToTable(stmt)
		locals[idx] = &local
		localByName[local.Name] = &local
	}

	// Generate DDL for each model
	for idx, stmt := range stmts {
		if locals[idx] == nil {
			continue
		}
		local := *locals[idx]
		tbl := is.GetTable(stmt.Schema.Table)

		var q []string
		if tbl != nil {
			tbl.Model = models[idx]
			tbl.Reflect = reflect.ValueOf(tbl.Model)
			q = p.getDiff(local, *tbl)
		} else {
			q = p.getCreateQuery(local)
		}

		result.Tail = append(result.Tail, p.getConstraintsQuery(local, constraints, is, localByName)...)
		if len(q) > 0 {
			result.Queries = append(result.Queries, "\r\n\r\n-- Migrate Model: "+stmt.Schema.ModelType.PkgPath()+"."+stmt.Schema.ModelType.Name()+"("+stmt.Schema.Table+")")
			result.Queries = append(result.Queries, q...)
		}
	}

	return result
}
