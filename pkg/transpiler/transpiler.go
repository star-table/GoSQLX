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

// Package transpiler converts SQL from one dialect to another by parsing the
// input SQL, applying a chain of rewrite rules that mutate dialect-specific
// AST constructs in place, and then reformatting the result.
//
// Supported dialect pairs:
//   - MySQL → PostgreSQL
//   - PostgreSQL → MySQL
//   - PostgreSQL → SQLite
//
// For unsupported dialect pairs the SQL is parsed and reformatted without any
// dialect-specific rewrites (passthrough with normalisation).
//
// Example:
//
//	result, err := transpiler.Transpile(
//	    "CREATE TABLE t (id INT AUTO_INCREMENT PRIMARY KEY)",
//	    keywords.DialectMySQL,
//	    keywords.DialectPostgreSQL,
//	)
//	// result: "CREATE TABLE t (id SERIAL PRIMARY KEY)"
package transpiler

import (
	"fmt"
	"strings"

	"github.com/ajitpratap0/GoSQLX/pkg/formatter"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/parser"
)

// RewriteRule is a function that mutates an AST statement in-place to rewrite
// dialect-specific constructs. It returns an error if rewriting fails.
type RewriteRule func(stmt ast.Statement) error

// Transpile parses sql in the from dialect, applies all registered rewrite
// rules for the (from → to) dialect pair, and returns the reformatted SQL.
//
// If from == to, the SQL is parsed and reformatted with no rewrites applied.
// If no rules are registered for the pair, the SQL is returned normalised
// (parsed and reformatted without dialect-specific changes).
func Transpile(sql string, from, to keywords.SQLDialect) (string, error) {
	// Use ParseWithDialect so the tokenizer and parser understand dialect-
	// specific syntax (e.g. MySQL backtick identifiers, PG ILIKE, etc.).
	tree, err := parser.ParseWithDialect(sql, from)
	if err != nil {
		return "", fmt.Errorf("parse: %w", err)
	}

	// Apply rules for this dialect pair.
	rules := rulesFor(from, to)
	// The reserved-word set and quote style are target-dialect properties, so
	// they are computed once for all statements.
	reserved := reservedWordsForDialect(to)
	quote := '"'
	if to == keywords.DialectMySQL {
		quote = '`'
	}
	for _, stmt := range tree.Statements {
		for _, rule := range rules {
			if err := rule(stmt); err != nil {
				return "", fmt.Errorf("rewrite: %w", err)
			}
		}
		// Mark identifiers that must be quoted in the target dialect so the
		// formatter emits them quoted (e.g. PG reserved words like ORDER/USER).
		quoteReservedIdentifiers(stmt, reserved, quote)
	}

	// Format each statement and join with ";\n".
	parts := make([]string, 0, len(tree.Statements))
	for _, stmt := range tree.Statements {
		parts = append(parts, formatter.FormatStatement(stmt, ast.CompactStyle()))
	}
	return strings.Join(parts, ";\n"), nil
}

// quoteReservedIdentifiers walks a statement and sets the quote character of
// every Identifier that must be quoted in the target dialect: identifiers that
// were quoted in the source, identifiers whose name (or table qualifier) is a
// reserved word in the target dialect, and the table qualifier of a qualified
// asterisk (t.*) when the qualifier itself must be quoted. The quote character
// is the target dialect's identifier quote: double quote for PostgreSQL,
// backtick for MySQL.
//
// Quoting is applied per node: when any part of a qualified identifier is
// quoted, both the table qualifier and the name render quoted (e.g.
// t.`order` renders as "t"."order" for PostgreSQL). In PostgreSQL, quoted
// identifiers are case-sensitive while unquoted ones are folded to lower
// case, so a mixed-case table qualifier that is rendered quoted only matches
// a schema that preserves the exact case. Quoting an identifier that needs
// no quoting is always harmless.
//
// The reserved-word set for the target dialect is the official keyword list
// (see reservedWordsForDialect); the shared keyword tables alone are not
// sufficient because they omit reserved words such as USER in PostgreSQL and
// most of the official MySQL 8.0 reserved list. This is a rendering-only
// concern: parsing behavior is never changed here.
func quoteReservedIdentifiers(stmt ast.Statement, reserved map[string]bool, quote rune) {
	if reserved == nil {
		// No target-dialect reserved set: identifiers keep whatever quoting
		// the parser preserved from the source.
		return
	}
	// ColumnDef nodes are stored by value in CreateTableStatement.Columns, so
	// the walker below cannot mutate them; restyle their source quote
	// character directly (e.g. CREATE TABLE t (`MyCol` INT) → "MyCol" for
	// PostgreSQL). ALTER TABLE statements carry *ColumnDef pointers — the
	// parser's AlterStatement (via AlterTableOperation) and the legacy
	// AlterTableStatement action form — which are restyled in place here.
	if create, ok := stmt.(*ast.CreateTableStatement); ok {
		for i := range create.Columns {
			if create.Columns[i].Quote != 0 {
				create.Columns[i].Quote = quote
			}
		}
	}
	if alter, ok := stmt.(*ast.AlterStatement); ok {
		if op, ok := alter.Operation.(*ast.AlterTableOperation); ok &&
			op.ColumnDef != nil && op.ColumnDef.Quote != 0 {
			op.ColumnDef.Quote = quote
		}
	}
	if alter, ok := stmt.(*ast.AlterTableStatement); ok {
		for i := range alter.Actions {
			if alter.Actions[i].ColumnDef != nil && alter.Actions[i].ColumnDef.Quote != 0 {
				alter.Actions[i].ColumnDef.Quote = quote
			}
		}
	}
	ast.Inspect(stmt, func(n ast.Node) bool {
		ident, ok := n.(*ast.Identifier)
		if !ok {
			return true
		}
		// The asterisk of a qualified asterisk (t.*) is never quoted itself,
		// but its table qualifier may need quoting.
		if ident.Name == "*" {
			if ident.Quote != 0 || reserved[strings.ToUpper(ident.Table)] {
				ident.Quote = quote
			}
			return true
		}
		if ident.Quote != 0 || reserved[strings.ToUpper(ident.Name)] ||
			reserved[strings.ToUpper(ident.Table)] {
			ident.Quote = quote
		}
		return true
	})
}

// pgReservedWords is the official PostgreSQL reserved keyword list (all 77
// entries of the PostgreSQL keyword table's "reserved" category, including
// AND — unreachable as an identifier in practice, but kept for completeness).
// It is used for render-time quoting decisions because the shared keyword
// tables omit many PG reserved words (e.g. USER, DEFAULT, PRIMARY — see
// IsReserved probes). Quoting an identifier that is reserved in the target
// dialect is always safe, so this set is deliberately complete rather than
// minimal.
var pgReservedWords = map[string]bool{
	"ALL": true, "AND": true, "ANALYSE": true, "ANALYZE": true, "ANY": true,
	"ARRAY": true,
	"AS":    true, "ASC": true, "ASYMMETRIC": true, "BOTH": true, "CASE": true,
	"CAST": true, "CHECK": true, "COLLATE": true, "COLUMN": true,
	"CONSTRAINT": true, "CREATE": true, "CURRENT_CATALOG": true,
	"CURRENT_DATE": true, "CURRENT_ROLE": true, "CURRENT_TIME": true,
	"CURRENT_TIMESTAMP": true, "CURRENT_USER": true, "DEFAULT": true,
	"DEFERRABLE": true, "DESC": true, "DISTINCT": true, "DO": true, "ELSE": true,
	"END": true, "EXCEPT": true, "FALSE": true, "FETCH": true, "FOR": true,
	"FOREIGN": true, "FROM": true, "GRANT": true, "GROUP": true, "HAVING": true,
	"IN": true, "INITIALLY": true, "INTERSECT": true, "INTO": true,
	"LATERAL": true, "LEADING": true, "LIMIT": true, "LOCALTIME": true,
	"LOCALTIMESTAMP": true, "NOT": true, "NULL": true, "OFFSET": true,
	"ON": true, "ONLY": true, "OR": true, "ORDER": true, "PLACING": true,
	"PRIMARY": true, "REFERENCES": true, "RETURNING": true, "SELECT": true,
	"SESSION_USER": true, "SOME": true, "SYMMETRIC": true, "TABLE": true,
	"THEN": true, "TO": true, "TRAILING": true, "TRUE": true, "UNION": true,
	"UNIQUE": true, "USER": true, "USING": true, "VARIADIC": true,
	"WHEN": true, "WHERE": true, "WINDOW": true, "WITH": true,
}

// mysqlReservedWords is the official MySQL 8.0 reserved keyword list. The
// shared keyword tables omit most of it (a probe of the 261-word official list
// found only 70 marked reserved), so a dedicated rendering-only set is used.
// Backtick-quoting an identifier is always valid in MySQL, so this set is
// deliberately complete rather than minimal.
var mysqlReservedWords = map[string]bool{
	"ACCESSIBLE": true, "ADD": true, "ALL": true, "ALTER": true, "ANALYZE": true,
	"AND": true, "AS": true, "ASC": true, "ASENSITIVE": true, "BEFORE": true,
	"BETWEEN": true, "BIGINT": true, "BINARY": true, "BLOB": true, "BOTH": true,
	"BY": true, "CALL": true, "CASCADE": true, "CASE": true, "CHANGE": true,
	"CHAR": true, "CHARACTER": true, "CHECK": true, "COLLATE": true,
	"COLUMN": true, "CONDITION": true, "CONSTRAINT": true, "CONTINUE": true,
	"CONVERT": true, "CREATE": true, "CROSS": true, "CUBE": true,
	"CUME_DIST": true, "CURRENT_DATE": true, "CURRENT_TIME": true,
	"CURRENT_TIMESTAMP": true, "CURRENT_USER": true, "CURSOR": true,
	"DATABASE": true, "DATABASES": true, "DAY_HOUR": true,
	"DAY_MICROSECOND": true, "DAY_MINUTE": true, "DAY_SECOND": true,
	"DEC": true, "DECIMAL": true, "DECLARE": true, "DEFAULT": true,
	"DELAYED": true, "DELETE": true, "DENSE_RANK": true, "DESC": true,
	"DESCRIBE": true, "DETERMINISTIC": true, "DISTINCT": true,
	"DISTINCTROW": true, "DIV": true, "DOUBLE": true, "DROP": true, "DUAL": true,
	"EACH": true, "ELSE": true, "ELSEIF": true, "EMPTY": true, "ENCLOSED": true,
	"ESCAPED": true, "EXCEPT": true, "EXISTS": true, "EXIT": true,
	"EXPLAIN": true, "FALSE": true, "FETCH": true, "FIRST_VALUE": true,
	"FLOAT": true, "FLOAT4": true, "FLOAT8": true, "FOR": true, "FORCE": true,
	"FOREIGN": true, "FROM": true, "FULLTEXT": true, "FUNCTION": true,
	"GENERATED": true, "GET": true, "GET_MASTER_PUBLIC_KEY": true,
	"GRANT": true, "GROUP": true,
	"GROUPING": true, "GROUPS": true, "HAVING": true, "HIGH_PRIORITY": true,
	"HOUR_MICROSECOND": true, "HOUR_MINUTE": true, "HOUR_SECOND": true,
	"IF": true, "IGNORE": true, "IN": true, "INDEX": true, "INFILE": true,
	"INNER": true, "INOUT": true, "INSENSITIVE": true, "INSERT": true,
	"INT": true, "INT1": true, "INT2": true, "INT3": true, "INT4": true,
	"INT8": true, "INTEGER": true, "INTERVAL": true, "INTO": true,
	"IO_AFTER_GTIDS": true, "IO_BEFORE_GTIDS": true, "IS": true, "ITERATE": true,
	"JOIN": true, "JSON_TABLE": true, "KEY": true, "KEYS": true, "KILL": true,
	"LAG": true, "LAST_VALUE": true, "LATERAL": true, "LEAD": true,
	"LEADING": true, "LEAVE": true, "LEFT": true, "LIKE": true, "LIMIT": true,
	"LINEAR": true, "LINES": true, "LOAD": true, "LOCALTIME": true,
	"LOCALTIMESTAMP": true, "LOCK": true, "LONG": true, "LONGBLOB": true,
	"LONGTEXT": true, "LOOP": true, "LOW_PRIORITY": true, "MASTER_BIND": true,
	"MASTER_SSL_VERIFY_SERVER_CERT": true, "MATCH": true, "MAXVALUE": true,
	"MEDIUMBLOB": true, "MEDIUMINT": true, "MEDIUMTEXT": true,
	"MIDDLEINT": true, "MINUTE_MICROSECOND": true, "MINUTE_SECOND": true,
	"MOD": true, "MODIFIES": true, "NATURAL": true, "NOT": true,
	"NO_WRITE_TO_BINLOG": true, "NTH_VALUE": true, "NTILE": true, "NULL": true,
	"NUMERIC": true, "OF": true, "ON": true, "OPTIMIZE": true,
	"OPTIMIZER_COSTS": true, "OPTION": true, "OPTIONALLY": true, "OR": true,
	"ORDER": true, "OUT": true, "OUTER": true, "OUTFILE": true, "OVER": true,
	"PARTITION": true, "PERCENT_RANK": true, "PERSIST": true,
	"PERSIST_ONLY": true, "PRECISION": true, "PRIMARY": true,
	"PROCEDURE": true, "PURGE": true, "RANGE": true, "RANK": true, "READ": true,
	"READS": true, "READ_WRITE": true, "REAL": true, "RECURSIVE": true,
	"REFERENCES": true, "REGEXP": true, "RELEASE": true, "RENAME": true,
	"REPEAT": true, "REPLACE": true, "REQUIRE": true, "RESIGNAL": true,
	"RESTRICT": true, "RETURN": true, "RETURNING": true, "REVOKE": true,
	"RIGHT": true,
	"RLIKE": true, "ROW": true, "ROWS": true, "ROW_NUMBER": true,
	"SCHEMA": true, "SCHEMAS": true, "SECOND_MICROSECOND": true, "SELECT": true,
	"SENSITIVE": true, "SEPARATOR": true, "SET": true, "SHOW": true,
	"SIGNAL": true, "SMALLINT": true, "SPATIAL": true, "SPECIFIC": true,
	"SQL": true, "SQLEXCEPTION": true, "SQLSTATE": true, "SQLWARNING": true,
	"SQL_BIG_RESULT": true, "SQL_CALC_FOUND_ROWS": true, "SQL_SMALL_RESULT": true,
	"SSL": true, "STARTING": true, "STORED": true, "STRAIGHT_JOIN": true,
	"SYSTEM": true, "TABLE": true, "TERMINATED": true, "THEN": true,
	"TINYBLOB": true, "TINYINT": true, "TINYTEXT": true, "TO": true,
	"TRAILING": true, "TRIGGER": true, "TRUE": true, "UNDO": true,
	"UNION": true, "UNIQUE": true, "UNLOCK": true, "UNSIGNED": true,
	"UPDATE": true, "USAGE": true, "USE": true, "USING": true, "UTC_DATE": true,
	"UTC_TIME": true, "UTC_TIMESTAMP": true, "VALUES": true, "VARBINARY": true,
	"VARCHAR": true, "VARCHARACTER": true, "VARYING": true, "VIRTUAL": true,
	"WHEN": true, "WHERE": true, "WHILE": true, "WINDOW": true, "WITH": true,
	"WRITE": true, "XOR": true, "YEAR_MONTH": true, "ZEROFILL": true,
}

// reservedWordsForDialect returns the render-time reserved-word lookup set for
// the given target dialect. Dialects without a dedicated set return nil, in
// which case only identifiers that were quoted in the source are marked. The
// returned set is read-only: callers must not mutate it.
func reservedWordsForDialect(to keywords.SQLDialect) map[string]bool {
	switch to {
	case keywords.DialectPostgreSQL:
		return pgReservedWords
	case keywords.DialectMySQL:
		return mysqlReservedWords
	default:
		return nil
	}
}
