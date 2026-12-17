// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
)

// tryExpr checks a call followed by ?. The last result must be error.
// A standalone call discards earlier results; an assignment requires at
// least one earlier result and receives all of them.
func (check *Checker) tryExpr(x *operand, e *syntax.TryExpr, standalone bool) bool {
	if _, ok := syntax.Unparen(e.X).(*syntax.CallExpr); !ok {
		check.error(e.Pos(), InvalidCall, "? must follow a function or method call")
		check.use(syntax.UnpackListExpr(e.X)...)
		return false
	}

	kind := check.rawExpr(nil, x, e.X, false)
	if !x.isValid() {
		return false
	}

	results, _ := x.typ().(*Tuple)
	last := x.typ()
	if n := results.Len(); n > 0 {
		last = results.At(n - 1).Type()
	}
	if kind != statement || x.mode() != value || !Identical(last, universeError) {
		check.error(e.Pos(), WrongResultCount, "a ? call must return error as its last result")
		return false
	}
	if !standalone {
		switch results.Len() {
		case 0, 1:
			check.error(e.Pos(), WrongResultCount, "a ? call in an assignment must return at least one result before error")
			return false
		case 2:
			x.typ_ = results.At(0).Type()
		default:
			x.typ_ = NewTuple(results.vars[:results.Len()-1]...)
		}
	}

	if e.Handler == nil && (check.sig == nil || check.sig.results.Len() == 0 || !Identical(check.sig.results.At(check.sig.results.Len()-1).Type(), universeError)) {
		check.error(e.Pos(), WrongResultCount, "? requires the enclosing function to return error as its last result")
		return false
	}
	if standalone {
		check.recordTypeAndValue(e, novalue, (*Tuple)(nil), nil)
	}
	return true
}

func (check *Checker) tryHandler(ctxt stmtContext, t *syntax.TryExpr) {
	if t.Handler == nil {
		return
	}
	check.openScope(t.Handler, "? handler")
	defer check.closeScope()
	if name := t.ErrName; name != nil {
		v := newVar(LocalVar, name.Pos(), check.pkg, name.Value, universeError)
		check.declare(check.scope, name, v, t.Handler.Pos())
	}
	check.stmtList(ctxt, t.Handler.List)
}
