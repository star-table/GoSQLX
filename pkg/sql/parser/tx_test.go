package parser

import (
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
	"github.com/stretchr/testify/require"
)

func TestParseTransactionStatements(t *testing.T) {
	cases := []struct {
		sql    string
		action string
	}{
		{"BEGIN", "BEGIN"},
		{"BEGIN WORK", "BEGIN"},
		{"COMMIT", "COMMIT"},
		{"ROLLBACK", "ROLLBACK"},
		{"ROLLBACK TO SAVEPOINT sp1", "ROLLBACK"},
		{"SAVEPOINT sp1", "SAVEPOINT"},
		{"RELEASE SAVEPOINT sp1", "RELEASE SAVEPOINT"},
	}
	for _, c := range cases {
		tree, err := ParseWithDialect(c.sql, keywords.DialectMySQL)
		require.NoError(t, err, c.sql)
		ts, ok := tree.Statements[0].(*ast.TransactionStatement)
		require.True(t, ok, "%s: got %T", c.sql, tree.Statements[0])
		require.Equal(t, c.action, ts.Action, c.sql)
	}
}
