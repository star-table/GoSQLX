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

func TestTranspile_SameDialect_ReturnsEquivalent(t *testing.T) {
	sql := "SELECT id, name FROM users WHERE id = 1"
	result, err := transpiler.Transpile(sql, keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("Transpile: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}

func TestTranspile_InvalidSQL_ReturnsError(t *testing.T) {
	_, err := transpiler.Transpile("NOT VALID SQL !!!", keywords.DialectPostgreSQL, keywords.DialectMySQL)
	if err == nil {
		t.Fatal("expected error for invalid SQL")
	}
}

func TestTranspile_UnsupportedDialectPair_Passthrough(t *testing.T) {
	// Should either work (passthrough) or return a descriptive error — not panic.
	_, err := transpiler.Transpile("SELECT 1", keywords.DialectOracle, keywords.DialectClickHouse)
	_ = err // either outcome is acceptable as long as there is no panic
}

func TestTranspile_MySQLToPostgres_BasicSelect(t *testing.T) {
	sql := "SELECT id, name FROM users WHERE id = 1"
	result, err := transpiler.Transpile(sql, keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("Transpile: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty result")
	}
}

// TestTranspileReservedWordIdentifiers verifies that identifiers which are
// reserved words in the target dialect (or were quoted in the source) are
// emitted double-quoted when transpiling MySQL → PostgreSQL. Without quoting
// these render as invalid PostgreSQL (silent corruption).
func TestTranspileReservedWordIdentifiers(t *testing.T) {
	cases := []struct{ in, wantContains string }{
		{"SELECT `order`, `user` FROM t", `"order", "user"`},
		{"SELECT `group` FROM t", `"group"`},
		{"SELECT user FROM t", `"user"`},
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

func TestTranspileUpsertFamily(t *testing.T) {
	// INSERT IGNORE → ON CONFLICT DO NOTHING
	out, err := transpiler.Transpile("INSERT IGNORE INTO users (id, name) VALUES (1, 'a')", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err != nil {
		t.Fatalf("INSERT IGNORE: Transpile: %v", err)
	}
	if !strings.Contains(out, "ON CONFLICT DO NOTHING") {
		t.Errorf("INSERT IGNORE: output %q does not contain ON CONFLICT DO NOTHING", out)
	}

	// ON DUPLICATE KEY UPDATE 无法确定冲突目标 → 显式报错(禁止静默丢弃)
	_, err = transpiler.Transpile("INSERT INTO users (id, name) VALUES (1, 'a') ON DUPLICATE KEY UPDATE name = 'b'", keywords.DialectMySQL, keywords.DialectPostgreSQL)
	if err == nil {
		t.Fatal("ON DUPLICATE MySQL->PG: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "ON DUPLICATE") {
		t.Errorf("ON DUPLICATE MySQL->PG: error %q does not mention ON DUPLICATE", err)
	}

	// MySQL 方言渲染不丢弃
	out, err = transpiler.Transpile("INSERT INTO users (id, name) VALUES (1, 'a') ON DUPLICATE KEY UPDATE name = 'b'", keywords.DialectMySQL, keywords.DialectMySQL)
	if err != nil {
		t.Fatalf("ON DUPLICATE MySQL->MySQL: Transpile: %v", err)
	}
	if !strings.Contains(out, "ON DUPLICATE KEY UPDATE") {
		t.Errorf("ON DUPLICATE MySQL->MySQL: output %q does not contain ON DUPLICATE KEY UPDATE", out)
	}
}
