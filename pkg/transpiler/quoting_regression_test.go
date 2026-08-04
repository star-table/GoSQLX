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

package transpiler_test

import (
	"strings"
	"testing"

	"github.com/ajitpratap0/GoSQLX/pkg/sql/keywords"
	"github.com/ajitpratap0/GoSQLX/pkg/transpiler"
)

// TestTranspileQualifiedIdentifierQuoting verifies that the table qualifier of
// a qualified identifier is quoted when it is reserved in the target dialect,
// and that the asterisk of a qualified asterisk (t.*) is never quoted.
func TestTranspileQualifiedIdentifierQuoting(t *testing.T) {
	cases := []struct{ in, wantContains string }{
		// Qualified asterisk: table quoted, asterisk bare (regression: was "t"."*").
		{"SELECT `t`.* FROM t", `"t".*`},
		{"SELECT `order`.* FROM t", `"order".*`},
		// Unquoted reserved table qualifier (regression: was bare user.id).
		// Quoting is per node: a reserved qualifier quotes both parts.
		{"SELECT user.id FROM t", `"user"."id"`},
		// Quoted non-reserved column after an unquoted table.
		{"SELECT t.`order` FROM t", `"t"."order"`},
		// Unsafe characters survive as quoted identifiers (PG target).
		{"SELECT `a b` FROM t", `"a b"`},
	}
	for _, c := range cases {
		out, err := transpiler.Transpile(c.in, keywords.DialectMySQL, keywords.DialectPostgreSQL)
		if err != nil {
			t.Errorf("Transpile(%q): %v", c.in, err)
			continue
		}
		if !strings.Contains(out, c.wantContains) {
			t.Errorf("Transpile(%q) = %q, want contains %q", c.in, out, c.wantContains)
		}
	}
}

// TestTranspileMySQLTargetBacktickQuoting verifies that MySQL-target rendering
// quotes with backticks: source-quoted identifiers keep their quoting and
// MySQL reserved words are backticked even when the source left them bare.
func TestTranspileMySQLTargetBacktickQuoting(t *testing.T) {
	cases := []struct{ in, wantContains string }{
		// Source-quoted MySQL reserved word stays quoted, in MySQL style.
		{"SELECT `order` FROM t", "`order`"},
		// Unquoted MySQL 8.0 reserved word (parses as a plain identifier).
		{"SELECT dense_rank FROM t", "`dense_rank`"},
		// Source-quoted non-reserved identifier keeps its case-safe quoting.
		{"SELECT `MyCol` FROM t", "`MyCol`"},
		{"SELECT `a b` FROM t", "`a b`"},
		// Quoted column after an unquoted table qualifier: quoting is per
		// node, so the qualifier is backticked too (always valid in MySQL).
		{"SELECT t.`MyCol` FROM t", "`t`.`MyCol`"},
	}
	for _, c := range cases {
		out, err := transpiler.Transpile(c.in, keywords.DialectMySQL, keywords.DialectMySQL)
		if err != nil {
			t.Errorf("Transpile(%q): %v", c.in, err)
			continue
		}
		if !strings.Contains(out, c.wantContains) {
			t.Errorf("Transpile(%q) = %q, want contains %q", c.in, out, c.wantContains)
		}
	}
}

// TestTranspileQuotedNonReservedIdentifiers verifies that quoted non-reserved
// identifiers keep their quoting through every parse path that builds an
// *ast.Identifier (UPDATE SET, CREATE column, JOIN USING, INSERT column list,
// REPLACE column list, ON DUPLICATE KEY UPDATE, ON CONFLICT target/update).
func TestTranspileQuotedNonReservedIdentifiers(t *testing.T) {
	mysql := []struct{ in, wantContains string }{
		{"UPDATE t SET `MyCol` = 1", "`MyCol`"},
		{"CREATE TABLE t (`MyCol` INT)", "`MyCol`"},
		{"SELECT * FROM t JOIN u USING (`MyCol`)", "`MyCol`"},
		{"INSERT INTO t (`MyCol`) VALUES (1)", "`MyCol`"},
		{"REPLACE INTO t (`MyCol`) VALUES (1)", "`MyCol`"},
		{"INSERT INTO t (id) VALUES (1) ON CONFLICT (`MyCol`) DO UPDATE SET `MyCol` = EXCLUDED.`MyCol`", "`MyCol`"},
	}
	for _, c := range mysql {
		out, err := transpiler.Transpile(c.in, keywords.DialectMySQL, keywords.DialectMySQL)
		if err != nil {
			t.Errorf("Transpile(%q): %v", c.in, err)
			continue
		}
		if !strings.Contains(out, c.wantContains) {
			t.Errorf("Transpile(%q) = %q, want contains %q", c.in, out, c.wantContains)
		}
	}
	// PostgreSQL target: the same quoted identifiers render double-quoted so
	// the original case survives PG's unquoted lower-casing.
	pg := []struct{ in, wantContains string }{
		{"UPDATE t SET `MyCol` = 1", `"MyCol"`},
		{"CREATE TABLE t (`MyCol` INT)", `"MyCol"`},
	}
	for _, c := range pg {
		out, err := transpiler.Transpile(c.in, keywords.DialectMySQL, keywords.DialectPostgreSQL)
		if err != nil {
			t.Errorf("Transpile(%q): %v", c.in, err)
			continue
		}
		if !strings.Contains(out, c.wantContains) {
			t.Errorf("Transpile(%q) = %q, want contains %q", c.in, out, c.wantContains)
		}
	}
}

// TestTranspileAlterTableColumnDefQuoting verifies that ALTER TABLE column
// definitions get the same target-dialect quote restyle as CREATE TABLE
// (regression: backticks leaked into PostgreSQL output — and worse, the whole
// statement previously collapsed to just "ALTER" because the formatter had no
// case for the parser's AlterStatement node).
func TestTranspileAlterTableColumnDefQuoting(t *testing.T) {
	// MySQL → PG: quoted column defs restyle to double quotes, no backticks.
	pg := []struct{ in, wantContains string }{
		{"ALTER TABLE t ADD COLUMN `MyCol` INT", `"MyCol"`},
		{"ALTER TABLE t ADD COLUMN `order` INT", `"order"`},
		{"ALTER TABLE t ADD COLUMN `MyCol` INT NOT NULL", `"MyCol"`},
	}
	for _, c := range pg {
		out, err := transpiler.Transpile(c.in, keywords.DialectMySQL, keywords.DialectPostgreSQL)
		if err != nil {
			t.Errorf("Transpile(%q): %v", c.in, err)
			continue
		}
		if !strings.HasPrefix(out, "ALTER TABLE") {
			t.Errorf("Transpile(%q) = %q, statement lost (want ALTER TABLE ...)", c.in, out)
		}
		if !strings.Contains(out, c.wantContains) {
			t.Errorf("Transpile(%q) = %q, want contains %q", c.in, out, c.wantContains)
		}
		if strings.Contains(out, "`") {
			t.Errorf("Transpile(%q) = %q, backticks leaked into PostgreSQL output", c.in, out)
		}
	}
	// MySQL target keeps backticks.
	out, err := transpiler.Transpile("ALTER TABLE t ADD COLUMN `MyCol` INT", keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile(ALTER TABLE MySQL target): %v", err)
	}
	if !strings.Contains(out, "`MyCol`") {
		t.Errorf("Transpile(ALTER TABLE MySQL target) = %q, want contains `MyCol`", out)
	}
}

// TestTranspileQuotedAsteriskIdentifier verifies that a source-quoted `*`
// identifier renders quoted (e.g. SELECT `*`) instead of collapsing into the
// bare all-columns wildcard, while unquoted * and qualified t.* keep their
// existing rendering.
func TestTranspileQuotedAsteriskIdentifier(t *testing.T) {
	// MySQL → PG: quoted `*` keeps quoting.
	out, err := transpiler.Transpile("SELECT `*` FROM t", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT `*` FROM t", err)
	}
	if !strings.Contains(out, `"*"`) {
		t.Errorf("Transpile(SELECT `*` FROM t) = %q, want contains %q", out, `"*"`)
	}
	if strings.Contains(out, "SELECT * FROM") {
		t.Errorf("Transpile(SELECT `*` FROM t) = %q, quoted asterisk collapsed to bare wildcard", out)
	}
	// MySQL → MySQL: backticks preserved.
	out, err = transpiler.Transpile("SELECT `*` FROM t", keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT `*` FROM t", err)
	}
	if !strings.Contains(out, "`*`") {
		t.Errorf("Transpile(SELECT `*` FROM t) = %q, want contains `*`", out)
	}
	// Unquoted wildcard still renders bare.
	out, err = transpiler.Transpile("SELECT * FROM t", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT * FROM t", err)
	}
	if !strings.Contains(out, "SELECT * FROM") {
		t.Errorf("Transpile(SELECT * FROM t) = %q, unquoted wildcard must stay bare", out)
	}
	// Qualified asterisk keeps a bare asterisk with a quoted qualifier.
	out, err = transpiler.Transpile("SELECT `t`.* FROM t", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT `t`.* FROM t", err)
	}
	if !strings.Contains(out, `"t".*`) {
		t.Errorf("Transpile(SELECT `t`.* FROM t) = %q, want contains %q", out, `"t".*`)
	}
}

// TestTranspileMySQLReservedPersist verifies that PERSIST — an official MySQL
// 8.0 reserved word that GoSQLX does not tokenize, so it parses as a bare
// identifier — is backtick-quoted on a MySQL target (regression: it rendered
// bare, which is invalid MySQL), and stays bare on a PostgreSQL target where
// it is not reserved.
func TestTranspileMySQLReservedPersist(t *testing.T) {
	out, err := transpiler.Transpile("SELECT persist FROM t", keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT persist FROM t", err)
	}
	if !strings.Contains(out, "`persist`") {
		t.Errorf("Transpile(SELECT persist FROM t) = %q, want contains `persist`", out)
	}
	out, err = transpiler.Transpile("SELECT persist FROM t", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", "SELECT persist FROM t", err)
	}
	if !strings.Contains(out, "SELECT persist FROM t") {
		t.Errorf("Transpile(SELECT persist FROM t) = %q, want bare persist on PG target", out)
	}
}

// TestTranspileMySQLToPGRoundtripStable verifies that the MySQL→PG output is
// stable: transpiling it again (PG→PG) yields the same SQL with no additional
// quoting applied.
func TestTranspileMySQLToPGRoundtripStable(t *testing.T) {
	in := "SELECT `order`, `a b` FROM t"
	out1, err := transpiler.Transpile(in, keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", in, err)
	}
	out2, err := transpiler.Transpile(out1, keywords.DialectPostgreSQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", out1, err)
	}
	if out1 != out2 {
		t.Errorf("MySQL→PG output not stable under PG→PG re-transpile:\n  first:  %q\n  second: %q", out1, out2)
	}
	// MySQL→MySQL output is stable under a second MySQL→MySQL transpile.
	m1, err := transpiler.Transpile(in, keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", in, err)
	}
	m2, err := transpiler.Transpile(m1, keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile(%q): %v", m1, err)
	}
	if m1 != m2 {
		t.Errorf("MySQL→MySQL output not stable under re-transpile:\n  first:  %q\n  second: %q", m1, m2)
	}
}
