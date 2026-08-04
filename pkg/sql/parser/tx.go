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

// Package parser - tx.go
// MySQL transaction control statement parsing (BEGIN/COMMIT/ROLLBACK/
// SAVEPOINT/RELEASE SAVEPOINT).

package parser

import (
	"strings"

	"github.com/ajitpratap0/GoSQLX/pkg/models"
	"github.com/ajitpratap0/GoSQLX/pkg/sql/ast"
)

// parseTransactionStatement parses MySQL transaction control statements:
//
//	BEGIN [WORK]
//	START TRANSACTION
//	COMMIT
//	ROLLBACK [TO SAVEPOINT <name>]
//	SAVEPOINT <name>
//	RELEASE SAVEPOINT <name>
//
// The leading verb token(s) have already been consumed by parseStatement;
// "leading" carries their original source text so RawSQL reproduces the
// input exactly (e.g. "START TRANSACTION" keeps START even though its
// Action is "BEGIN"). The rest of the statement body is consumed
// token-by-token until ';' or EOF, capturing the raw text for round-trip
// fidelity. The action classifies the operation for downstream
// transaction-manager wiring.
func (p *Parser) parseTransactionStatement(action, leading string) (ast.Statement, error) {
	var rawParts []string
	rawParts = append(rawParts, strings.Split(leading, " ")...)
	for {
		t := p.currentToken.Token.Type
		if t == models.TokenTypeEOF || t == models.TokenTypeSemicolon {
			break
		}
		if p.currentToken.Token.Value != "" {
			rawParts = append(rawParts, p.currentToken.Token.Value)
		}
		p.advance()
	}
	stmt := ast.GetTransactionStatement()
	stmt.Action = action
	stmt.RawSQL = strings.Join(rawParts, " ")
	return stmt, nil
}
