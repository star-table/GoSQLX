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

package parser

import (
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
)

// TestMySQLUserVariable verifies that @name in the MySQL dialect parses as a
// UserVariable node (name without the @ prefix), not as a SQL Server-style
// placeholder literal.
func TestMySQLUserVariable(t *testing.T) {
	tree, err := ParseWithDialect("SELECT @x, @name FROM users", keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("ParseWithDialect failed: %v", err)
	}
	sel, ok := tree.Statements[0].(*ast.SelectStatement)
	if !ok {
		t.Fatalf("got %T, want *ast.SelectStatement", tree.Statements[0])
	}
	uv, ok := sel.Columns[0].(*ast.UserVariable)
	if !ok {
		t.Fatalf("got %T, want *ast.UserVariable", sel.Columns[0])
	}
	if uv.Name != "x" {
		t.Errorf("Name = %q, want %q", uv.Name, "x")
	}
	if got := uv.SQL(); got != "@x" {
		t.Errorf("SQL() = %q, want %q", got, "@x")
	}
	// Second projection too.
	uv2, ok := sel.Columns[1].(*ast.UserVariable)
	if !ok {
		t.Fatalf("got %T, want *ast.UserVariable", sel.Columns[1])
	}
	if uv2.Name != "name" {
		t.Errorf("Name = %q, want %q", uv2.Name, "name")
	}
}
