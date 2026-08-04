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

// TestMySQLKeywordFunctionNames verifies that MySQL keywords usable as
// function names (LEFT, RIGHT, TRUNCATE) parse as FunctionCall nodes in the
// MySQL dialect. These are reserved tokens in the shared keyword table, so
// they must be accepted explicitly when followed by '('.
func TestMySQLKeywordFunctionNames(t *testing.T) {
	for _, sql := range []string{
		"SELECT LEFT(name, 3) FROM users",
		"SELECT RIGHT(name, 3) FROM users",
		"SELECT TRUNCATE(4.567, 2)",
	} {
		tree, err := ParseWithDialect(sql, keywords.DialectMySQL)
		if err != nil {
			t.Errorf("ParseWithDialect(%q, MySQL) failed: %v", sql, err)
			continue
		}
		sel, ok := tree.Statements[0].(*ast.SelectStatement)
		if !ok {
			t.Errorf("ParseWithDialect(%q): got %T, want *ast.SelectStatement", sql, tree.Statements[0])
			continue
		}
		if len(sel.Columns) == 0 {
			t.Errorf("ParseWithDialect(%q): no columns", sql)
			continue
		}
		if _, ok := sel.Columns[0].(*ast.FunctionCall); !ok {
			t.Errorf("ParseWithDialect(%q): got %T, want *ast.FunctionCall", sql, sel.Columns[0])
		}
	}
}

// TestMySQLKeywordFunctionNamesRejectedInPG verifies the keyword-function-name
// acceptance is dialect-gated: LEFT/RIGHT/TRUNCATE(...) must keep failing in
// the PostgreSQL dialect, where they are not valid function names.
func TestMySQLKeywordFunctionNamesRejectedInPG(t *testing.T) {
	for _, sql := range []string{
		"SELECT LEFT(name, 3) FROM users",
		"SELECT TRUNCATE(4.567, 2)",
	} {
		if _, err := ParseWithDialect(sql, keywords.DialectPostgreSQL); err == nil {
			t.Errorf("ParseWithDialect(%q, PostgreSQL): expected error, got nil", sql)
		}
	}
}
