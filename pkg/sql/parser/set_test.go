package parser

import (
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
)

func TestParseSetStatement(t *testing.T) {
	cases := []struct {
		sql  string
		kind string
	}{
		{"SET NAMES utf8mb4", "NAMES"},
		{"SET autocommit = 0", "AUTOCOMMIT"},
		{"SET TRANSACTION ISOLATION LEVEL READ COMMITTED", "TRANSACTION"},
		{"SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY", "CHARACTERISTICS"},
		{"SET SESSION sql_mode = 'STRICT'", "SESSION"},
		{"SET @x = 1", "VAR"},
		{"SET max_connections = 100", "VAR"},
	}
	for _, c := range cases {
		tree, err := ParseWithDialect(c.sql, keywords.DialectMySQL)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", c.sql, err)
		}
		ss, ok := tree.Statements[0].(*ast.SetStatement)
		if !ok {
			t.Fatalf("%s: got %T, want *ast.SetStatement", c.sql, tree.Statements[0])
		}
		if ss.Kind != c.kind {
			t.Errorf("%s: Kind = %q, want %q", c.sql, ss.Kind, c.kind)
		}
		// Render round-trip (MySQL dialect): SQL() must reproduce the input.
		if ss.SQL() != c.sql {
			t.Errorf("%s: SQL() = %q, want %q", c.sql, ss.SQL(), c.sql)
		}
	}
}
