// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
)

// initGuardVars checks the value bindings of a guard short declaration. The
// last result is consumed by the guard, not assigned to a source variable.
func (check *Checker) initGuardVars(lhs []*Var, rhs syntax.Expr) {
	values, commaOK := check.multiExpr(rhs, true)
	if values[0].isValid() {
		flag := values[len(values)-1]
		switch {
		case len(values) < 2 || !Identical(Default(flag.typ()), Typ[Bool]):
			check.error(rhs, WrongResultCount, "guard requires at least one value followed by bool")
		case len(values)-1 != len(lhs):
			check.errorf(rhs, WrongAssignCount, "guard assignment mismatch: %s but %s before bool", measure(len(lhs), "variable"), measure(len(values)-1, "value"))
		default:
			for i, v := range lhs {
				check.initVar(v, values[i], "guard assignment")
			}
			if commaOK && values[0].isValid() {
				check.assignment(flag, Typ[Bool], "guard condition")
				check.recordCommaOkTypes(rhs, values)
			}
			return
		}
	}
	for _, v := range lhs {
		if v.typ == nil {
			v.typ = Typ[Invalid]
		}
	}
}
