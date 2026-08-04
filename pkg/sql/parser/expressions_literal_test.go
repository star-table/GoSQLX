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

package parser_test

import (
	"strings"
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/parser"
)

// placeholderFinder records whether a placeholder LiteralValue for "?" was visited.
// (Custom Visitor: the ast package provides no VisitorFunc/WalkContinue helpers.)
type placeholderFinder struct {
	found bool
}

func (f *placeholderFinder) Visit(node ast.Node) (ast.Visitor, error) {
	if lv, ok := node.(*ast.LiteralValue); ok && lv.Type == "placeholder" && lv.Value == "?" {
		f.found = true
	}
	return f, nil
}

func TestMySQLPlaceholderQuestion(t *testing.T) {
	// MySQL dialect: "?" is a parameter placeholder (JDBC style).
	tree, err := parser.ParseWithDialect("SELECT * FROM users WHERE id = ?", keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("ParseWithDialect(mysql, %q) error: %v", "SELECT * FROM users WHERE id = ?", err)
	}
	stmt := tree.Statements[0]
	finder := &placeholderFinder{}
	if err := ast.Walk(finder, stmt); err != nil {
		t.Fatalf("ast.Walk error: %v", err)
	}
	if !finder.found {
		t.Errorf("expected placeholder LiteralValue for ?")
	}

	// Roundtrip: "?" must render unchanged and stay parseable.
	sqlOut := tree.SQL()
	if !strings.Contains(sqlOut, "?") {
		t.Errorf("SQL() = %q, want it to contain '?'", sqlOut)
	}
	if _, err := parser.ParseWithDialect(sqlOut, keywords.DialectMySQL); err != nil {
		t.Errorf("re-parse of rendered SQL %q failed: %v", sqlOut, err)
	}

	// PostgreSQL dialect: "?" remains the JSONB existence operator and must
	// keep parsing as an operator, not as a placeholder.
	if _, err := parser.ParseWithDialect(`SELECT data ? 'key' FROM t`, keywords.DialectPostgreSQL); err != nil {
		t.Errorf("ParseWithDialect(pg, %q) error: %v", `SELECT data ? 'key' FROM t`, err)
	}
}
