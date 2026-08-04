// Copyright 2026 GoSQLX Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package rules contains individual dialect rewrite rules used by the transpiler.
package rules

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
)

// userVariableErr is the error returned when a MySQL user variable (@name) is
// found during MySQL→PostgreSQL transpilation.
var userVariableErr = errors.New("user variables are not supported in PostgreSQL")

// MySQLUserVariableUnsupported rejects MySQL user variables (@name):
// PostgreSQL has no user variables, so silently passing them through would
// emit invalid SQL (previously @name was mis-tokenized as a SQL Server-style
// placeholder and passed through verbatim). The rule errors instead.
func MySQLUserVariableUnsupported(stmt ast.Statement) error {
	if err := ast.Walk(&userVariableRejecter{}, stmt); err != nil {
		return err
	}
	return nil
}

type userVariableRejecter struct{}

func (v *userVariableRejecter) Visit(node ast.Node) (ast.Visitor, error) {
	if _, ok := node.(*ast.UserVariable); ok {
		return nil, userVariableErr
	}
	return v, nil
}

// MySQLAutoIncrementToSerial rewrites columns that use the AUTO_INCREMENT
// constraint to use the PostgreSQL SERIAL (or BIGSERIAL) type instead.
//
// MySQL:      id INT AUTO_INCREMENT PRIMARY KEY
// PostgreSQL: id SERIAL PRIMARY KEY
func MySQLAutoIncrementToSerial(stmt ast.Statement) error {
	ct, ok := stmt.(*ast.CreateTableStatement)
	if !ok {
		return nil
	}
	for i := range ct.Columns {
		col := &ct.Columns[i]
		// AUTO_INCREMENT is stored as a boolean flag on ColumnConstraint,
		// but the parser may also emit it as a constraint with Type "AUTO_INCREMENT".
		// Check both representations.
		hasAutoInc := false
		newConstraints := col.Constraints[:0]
		for _, c := range col.Constraints {
			if c.AutoIncrement || strings.EqualFold(c.Type, "AUTO_INCREMENT") {
				hasAutoInc = true
				// Drop this constraint — it will be encoded in the type name.
				continue
			}
			newConstraints = append(newConstraints, c)
		}
		if hasAutoInc {
			col.Constraints = newConstraints
			switch strings.ToUpper(col.Type) {
			case "BIGINT":
				col.Type = "BIGSERIAL"
			default:
				col.Type = "SERIAL"
			}
		}
	}
	return nil
}

// MySQLBacktickToDoubleQuote is a no-op: the parser records the source quote
// character on identifier nodes, and the transpiler's quoting pass
// (quoteReservedIdentifiers) re-quotes identifiers with the target dialect's
// quote style before formatting.
func MySQLBacktickToDoubleQuote(_ ast.Statement) error {
	return nil
}

// MySQLLimitCommaToOffset is a no-op: the GoSQLX parser already normalises
// MySQL's `LIMIT offset, count` syntax into the AST's Limit / Offset fields,
// which are emitted by the formatter in standard `LIMIT n OFFSET m` form.
func MySQLLimitCommaToOffset(_ ast.Statement) error {
	return nil
}

// MySQLInsertIgnoreToOnConflictNothing rewrites MySQL's INSERT IGNORE into the
// PostgreSQL ON CONFLICT DO NOTHING form. DO NOTHING needs no conflict target
// (unlike DO UPDATE), so the rewrite is always valid.
//
// MySQL:      INSERT IGNORE INTO users (id) VALUES (1)
// PostgreSQL: INSERT INTO users (id) VALUES (1) ON CONFLICT DO NOTHING
func MySQLInsertIgnoreToOnConflictNothing(stmt ast.Statement) error {
	ins, ok := stmt.(*ast.InsertStatement)
	if !ok || !ins.Ignore {
		return nil
	}
	ins.Ignore = false
	ins.OnConflict = &ast.OnConflict{
		Action: ast.OnConflictAction{DoNothing: true},
	}
	return nil
}

// MySQLOnDuplicateUnsupported rejects MySQL's ON DUPLICATE KEY UPDATE when
// transpiling to PostgreSQL. PostgreSQL requires a conflict target for
// DO UPDATE ("ON CONFLICT DO UPDATE requires inference specification or
// constraint name"), and the target cannot be inferred without schema
// knowledge — silently dropping the clause would corrupt data, so error out
// instead.
func MySQLOnDuplicateUnsupported(stmt ast.Statement) error {
	ins, ok := stmt.(*ast.InsertStatement)
	if !ok || ins.OnDuplicateKey == nil {
		return nil
	}
	return fmt.Errorf("ON DUPLICATE KEY UPDATE requires a conflict target; use ON CONFLICT (target) DO UPDATE ...")
}

// MySQLBooleanToPgBool rewrites TINYINT columns (MySQL's conventional boolean
// representation) to BOOLEAN for PostgreSQL.
//
// Only TINYINT with no explicit size argument or TINYINT(1) is rewritten.
//
// MySQL:      active TINYINT(1)  or  active TINYINT
// PostgreSQL: active BOOLEAN
func MySQLBooleanToPgBool(stmt ast.Statement) error {
	ct, ok := stmt.(*ast.CreateTableStatement)
	if !ok {
		return nil
	}
	for i := range ct.Columns {
		col := &ct.Columns[i]
		// ColumnDef.Type is a bare type string like "TINYINT", "TINYINT(1)", etc.
		t := strings.ToUpper(strings.TrimSpace(col.Type))
		if t == "TINYINT" || t == "TINYINT(1)" {
			col.Type = "BOOLEAN"
		}
	}
	return nil
}
