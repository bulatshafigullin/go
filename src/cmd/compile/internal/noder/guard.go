// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
)

// Expand a guard into a temporary assignment, a failure branch, and the
// original declaration. The declaration only takes effect on success.
func (v soppoLowerer) expandGuard(g *syntax.GuardStmt) (*syntax.AssignStmt, *syntax.IfStmt) {
	pos := g.Pos()
	rhs := g.Bind.Rhs
	results := rhs.GetTypeInfo().Type.(*types2.Tuple)
	defs := make([]syntax.Expr, results.Len())
	values := make([]syntax.Expr, len(defs)-1)
	for i := range values {
		defs[i], values[i] = v.temp(pos, results.At(i).Type())
	}
	flagDef, flag := v.temp(pos, results.At(len(values)).Type())
	defs[len(values)] = flagDef
	g.Bind.Rhs = tryList(pos, values)

	eval := &syntax.AssignStmt{Op: syntax.Def, Lhs: tryList(pos, defs), Rhs: rhs}
	eval.SetPos(pos)
	cond := &syntax.Operation{Op: syntax.Not, X: flag}
	cond.SetPos(pos)
	cond.SetTypeInfo(tryValueInfo(types2.Typ[types2.Bool]))
	branch := &syntax.IfStmt{Cond: cond, Then: g.Else}
	branch.SetPos(pos)
	return eval, branch
}
