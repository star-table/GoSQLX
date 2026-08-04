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

// SetStatement represents a MySQL SET statement.
//
// Phase 2 uses a lightweight "structured Kind + RawSQL rendering" approach:
// Kind drives policy dispatch (whitelist / unsupported) at the engine layer,
// RawSQL preserves the original statement text for faithful MySQL-dialect
// rendering without full expression modeling.
type SetStatement struct {
	Kind   string // NAMES | AUTOCOMMIT | TRANSACTION | CHARACTERISTICS | SESSION | GLOBAL | VAR | DEFAULT
	RawSQL string // Original SET statement text for round-trip fidelity
}

func (s *SetStatement) statementNode()      {}
func (s SetStatement) TokenLiteral() string { return "SET" }
func (s *SetStatement) SQL() string         { return s.RawSQL }
func (s *SetStatement) Children() []Node    { return nil }
