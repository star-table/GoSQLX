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
	for _, stmt := range tree.Statements {
		for _, rule := range rules {
			if err := rule(stmt); err != nil {
				return "", fmt.Errorf("rewrite: %w", err)
			}
		}
		// Mark identifiers that must be quoted in the target dialect so the
		// formatter emits them quoted (e.g. PG reserved words like ORDER/USER).
		quoteReservedIdentifiers(stmt, to)
	}

	// Format each statement and join with ";\n".
	parts := make([]string, 0, len(tree.Statements))
	for _, stmt := range tree.Statements {
		parts = append(parts, formatter.FormatStatement(stmt, ast.CompactStyle()))
	}
	return strings.Join(parts, ";\n"), nil
}

// quoteReservedIdentifiers walks a statement and marks every Identifier whose
// name is a reserved word in the target dialect (or that was quoted in the
// source) with Quoted=true, so rendering wraps it in double quotes.
//
// The reserved-word set for the target dialect is the official keyword list
// (see reservedWordsForDialect); the shared keyword tables alone are not
// sufficient because they omit reserved words such as USER in PostgreSQL.
// This is a rendering-only concern: parsing behavior is never changed here.
func quoteReservedIdentifiers(stmt ast.Statement, to keywords.SQLDialect) {
	reserved := reservedWordsForDialect(to)
	ast.Inspect(stmt, func(n ast.Node) bool {
		if ident, ok := n.(*ast.Identifier); ok {
			if ident.Quoted || reserved[strings.ToUpper(ident.Name)] {
				ident.Quoted = true
			}
		}
		return true
	})
}

// pgReservedWords is the official PostgreSQL reserved keyword list. It is
// used for render-time quoting decisions because the shared keyword tables
// omit many PG reserved words (e.g. USER, DEFAULT, PRIMARY — see IsReserved
// probes). Quoting an identifier that is reserved in the target dialect is
// always safe, so this set is deliberately complete rather than minimal.
var pgReservedWords = map[string]bool{
	"ALL": true, "ANALYSE": true, "ANALYZE": true, "ANY": true, "ARRAY": true,
	"AS": true, "ASC": true, "ASYMMETRIC": true, "BOTH": true, "CASE": true,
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

// reservedWordsForDialect returns the render-time reserved-word lookup set for
// the given target dialect. Dialects without a dedicated set return nil, in
// which case only identifiers that were quoted in the source are marked.
func reservedWordsForDialect(to keywords.SQLDialect) map[string]bool {
	switch to {
	case keywords.DialectPostgreSQL:
		set := make(map[string]bool, len(pgReservedWords))
		for w := range pgReservedWords {
			set[w] = true
		}
		return set
	default:
		return nil
	}
}
