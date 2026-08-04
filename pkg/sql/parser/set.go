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
	"strings"

	"github.com/ajitpratap0/GoSQLX/pkg/models"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
)

// parseSetStatement parses a MySQL SET statement, classifying it by the first
// keyword after SET and preserving the remainder as RawSQL:
//
//	SET NAMES charset [COLLATE ...]
//	SET autocommit = n
//	SET TRANSACTION ... (e.g. ISOLATION LEVEL READ COMMITTED)
//	SET SESSION CHARACTERISTICS AS TRANSACTION ...
//	SET [SESSION|GLOBAL] var = val
//	SET @var = expr
//
// The statement body is consumed permissively to the terminator (';' or EOF)
// with balanced-paren tracking; no expression-level modeling yet.
func (p *Parser) parseSetStatement() (ast.Statement, error) {
	p.advance() // consume SET

	upper := strings.ToUpper(p.currentToken.Token.Value)
	stmt := ast.GetSetStatement()

	// rawParts accumulates token values for RawSQL; the SET keyword is
	// captured here (consumed above) and quoted tokens re-attach their
	// quote characters later so SQL() round-trips the original text.
	rawParts := []string{"SET"}

	switch upper {
	case "NAMES":
		stmt.Kind = "NAMES"
	case "AUTOCOMMIT":
		stmt.Kind = "AUTOCOMMIT"
	case "TRANSACTION":
		stmt.Kind = "TRANSACTION"
	case "SESSION":
		rawParts = append(rawParts, p.currentToken.Token.Value) // SESSION
		p.advance()
		if strings.EqualFold(p.currentToken.Token.Value, "CHARACTERISTICS") {
			stmt.Kind = "CHARACTERISTICS"
		} else {
			stmt.Kind = "SESSION"
		}
	case "GLOBAL":
		stmt.Kind = "GLOBAL"
		rawParts = append(rawParts, p.currentToken.Token.Value) // GLOBAL
		p.advance()
	default:
		stmt.Kind = "VAR"
	}

	// Consume the rest of the statement body, capturing token values for
	// RawSQL.
	depth := 0
	for {
		t := p.currentToken.Token.Type
		if t == models.TokenTypeEOF {
			break
		}
		if t == models.TokenTypeSemicolon && depth == 0 {
			break
		}
		val := p.currentToken.Token.Value
		if q := p.currentToken.Token.Quote; q != 0 && val != "" {
			val = string(q) + val + string(q)
		}
		// MySQL user variables tokenize with the name WITHOUT the leading @;
		// re-attach it so RawSQL round-trips the original text (SET @x = 1).
		if t == models.TokenTypeUserVariable && val != "" {
			val = "@" + val
		}
		if val != "" {
			rawParts = append(rawParts, val)
		}
		if t == models.TokenTypeLParen {
			depth++
		} else if t == models.TokenTypeRParen {
			depth--
		}
		p.advance()
	}
	stmt.RawSQL = strings.Join(rawParts, " ")
	return stmt, nil
}
