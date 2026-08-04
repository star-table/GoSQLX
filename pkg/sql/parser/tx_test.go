package parser

import (
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
)

func TestParseTransactionStatements(t *testing.T) {
	cases := []struct {
		sql    string
		action string
	}{
		{"BEGIN", "BEGIN"},
		{"BEGIN WORK", "BEGIN"},
		{"START TRANSACTION", "BEGIN"},
		{"COMMIT", "COMMIT"},
		{"ROLLBACK", "ROLLBACK"},
		{"ROLLBACK TO SAVEPOINT sp1", "ROLLBACK"},
		{"SAVEPOINT sp1", "SAVEPOINT"},
		{"RELEASE SAVEPOINT sp1", "RELEASE SAVEPOINT"},
	}
	for _, c := range cases {
		tree, err := ParseWithDialect(c.sql, keywords.DialectMySQL)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", c.sql, err)
		}
		ts, ok := tree.Statements[0].(*ast.TransactionStatement)
		if !ok {
			t.Fatalf("%s: got %T, want *ast.TransactionStatement", c.sql, tree.Statements[0])
		}
		if ts.Action != c.action {
			t.Errorf("%s: Action = %q, want %q", c.sql, ts.Action, c.action)
		}
		// Render round-trip (MySQL dialect): SQL() must reproduce the input.
		if ts.SQL() != c.sql {
			t.Errorf("%s: SQL() = %q, want %q", c.sql, ts.SQL(), c.sql)
		}
	}
}

func TestParseStartRequiresTransaction(t *testing.T) {
	// START is only a transaction begin when followed by TRANSACTION.
	// Other START statements (START SLAVE, START REPLICA,
	// START GROUP_REPLICATION, ...) must not be misparsed as transactions.
	for _, sql := range []string{"START SLAVE", "START REPLICA", "START GROUP_REPLICATION"} {
		tree, err := ParseWithDialect(sql, keywords.DialectMySQL)
		if err == nil {
			t.Fatalf("%s: expected error, got statement %T", sql, tree.Statements[0])
		}
	}
}
