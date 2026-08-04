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

// UserVariable represents a MySQL user variable reference (@name).
//
// The Name field holds the variable name WITHOUT the leading '@' (e.g. "x"
// for "@x"); SQL() re-attaches it so round-trip rendering reproduces the
// original text.
type UserVariable struct {
	Name string
}

func (u *UserVariable) expressionNode()     {}
func (u UserVariable) TokenLiteral() string { return "@" + u.Name }
func (u *UserVariable) SQL() string         { return "@" + u.Name }
func (u *UserVariable) Children() []Node    { return nil }
