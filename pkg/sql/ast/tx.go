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

package ast

// TransactionStatement represents a MySQL transaction control statement.
//
// Phase 2 uses a lightweight "structured Action + RawSQL rendering" approach:
// Action classifies the transaction operation (BEGIN, COMMIT, ROLLBACK,
// SAVEPOINT, RELEASE SAVEPOINT) for future transaction-manager wiring, while
// RawSQL preserves the original statement text for faithful MySQL-dialect
// rendering without full expression modeling.
type TransactionStatement struct {
	Action string // BEGIN | COMMIT | ROLLBACK | SAVEPOINT | RELEASE SAVEPOINT
	RawSQL string // Original statement text for round-trip fidelity
}

func (t *TransactionStatement) statementNode()      {}
func (t TransactionStatement) TokenLiteral() string { return t.Action }
func (t *TransactionStatement) SQL() string         { return t.RawSQL }
func (t *TransactionStatement) Children() []Node    { return nil }
