// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
	"strconv"
)

// lowerSoppoStatements replaces checked ? expressions and guards with ordinary
// Go statements. Do this before range-over-func lowering, which needs to see
// the resulting control flow.
func lowerSoppoStatements(pkg *types2.Package, info *types2.Info, files []*syntax.File) {
	var next int
	v := soppoLowerer{pkg: pkg, info: info, next: &next}
	for _, file := range files {
		if file.NeedsSoppoLowering {
			syntax.Walk(file, v)
		}
	}
}

type soppoLowerer struct {
	pkg     *types2.Package
	info    *types2.Info
	next    *int
	results *types2.Tuple
}

func (v soppoLowerer) Visit(n syntax.Node) syntax.Visitor {
	switch n := n.(type) {
	case nil:
		return nil
	case *syntax.FuncDecl:
		v.results = v.info.Defs[n.Name].Type().(*types2.Signature).Results()
	case *syntax.FuncLit:
		v.results = n.GetTypeInfo().Type.(*types2.Signature).Results()
	case *syntax.BlockStmt:
		n.List = v.stmts(n.List)
	case *syntax.CaseClause:
		n.Body = v.stmts(n.Body)
	case *syntax.CommClause:
		n.Body = v.stmts(n.Body)
	}
	return v
}

func (v soppoLowerer) stmts(list []syntax.Stmt) []syntax.Stmt {
	var out []syntax.Stmt
	for i, s := range list {
		// If this statement has labels, keep them on the first statement
		// of the expansion. A short declaration must remain in this block.
		inner := &s
		for {
			label, ok := (*inner).(*syntax.LabeledStmt)
			if !ok {
				break
			}
			inner = &label.Stmt
		}
		var eval, bind *syntax.AssignStmt
		var branch *syntax.IfStmt
		bindBeforeBranch := false
		if g, ok := (*inner).(*syntax.GuardStmt); ok {
			bind = g.Bind
			eval, branch = v.expandGuard(g)
		} else if t := syntax.TryFromStmt(*inner); t != nil {
			bind, _ = (*inner).(*syntax.AssignStmt)
			eval, branch = v.expandTry(t, bind)
			bindBeforeBranch = t.Handler != nil
		} else {
			if out != nil {
				out = append(out, s)
			}
			continue
		}

		*inner = eval
		if out == nil {
			out = append(make([]syntax.Stmt, 0, len(list)+2), list[:i]...)
		}
		out = append(out, s)
		if bind != nil && bindBeforeBranch {
			out = append(out, bind)
		}
		out = append(out, branch)
		if bind != nil && !bindBeforeBranch {
			out = append(out, bind)
		}
	}
	if out == nil {
		return list
	}
	return out
}

func (v soppoLowerer) expandTry(try *syntax.TryExpr, assign *syntax.AssignStmt) (*syntax.AssignStmt, *syntax.IfStmt) {
	pos := try.Pos()
	errType := types2.Universe.Lookup("error").Type()
	errDef, err := v.temp(pos, errType)
	var lhs syntax.Expr = errDef
	if results, ok := try.X.GetTypeInfo().Type.(*types2.Tuple); ok {
		defs := make([]syntax.Expr, results.Len())
		defs[len(defs)-1] = errDef
		if assign == nil {
			for i := range defs[:len(defs)-1] {
				defs[i] = syntax.NewName(pos, "_")
			}
		} else {
			values := make([]syntax.Expr, len(defs)-1)
			for i := range values {
				defs[i], values[i] = v.temp(pos, results.At(i).Type())
			}
			assign.Rhs = tryList(pos, values)
		}
		lhs = tryList(pos, defs)
	}
	eval := &syntax.AssignStmt{Op: syntax.Def, Lhs: lhs, Rhs: try.X}
	eval.SetPos(pos)

	nilValue := v.use(pos, types2.Universe.Lookup("nil"), errType)
	cond := &syntax.Operation{Op: syntax.Neq, X: err, Y: nilValue}
	cond.SetPos(pos)
	cond.SetTypeInfo(tryValueInfo(types2.Typ[types2.Bool]))

	if body := try.Handler; body != nil {
		if name := try.ErrName; name != nil && name.Value != "_" {
			bind := &syntax.AssignStmt{Op: syntax.Def, Lhs: name, Rhs: v.use(name.Pos(), v.info.Uses[err], errType)}
			bind.SetPos(name.Pos())
			body.List = append([]syntax.Stmt{bind}, body.List...)
		}
		guard := &syntax.IfStmt{Cond: cond, Then: body}
		guard.SetPos(pos)
		return eval, guard
	}

	body := &syntax.BlockStmt{Rbrace: pos}
	body.SetPos(pos)
	results := make([]syntax.Expr, v.results.Len())
	for i := 0; i < len(results)-1; i++ {
		def, use := v.temp(pos, v.results.At(i).Type())
		// An uninitialized variable gives the zero value even for a type
		// parameter or a type whose source name is shadowed at this point.
		decl := &syntax.VarDecl{NameList: []*syntax.Name{def}}
		decl.SetPos(pos)
		stmt := &syntax.DeclStmt{DeclList: []syntax.Decl{decl}}
		stmt.SetPos(pos)
		body.List = append(body.List, stmt)
		results[i] = use
	}
	results[len(results)-1] = v.use(pos, v.info.Uses[err], errType)
	ret := &syntax.ReturnStmt{Results: tryList(pos, results)}
	ret.SetPos(pos)
	body.List = append(body.List, ret)

	guard := &syntax.IfStmt{Cond: cond, Then: body}
	guard.SetPos(pos)
	return eval, guard
}

func (v soppoLowerer) temp(pos syntax.Pos, typ types2.Type) (def, use *syntax.Name) {
	name := "#soppo" + strconv.Itoa(*v.next)
	(*v.next)++
	obj := types2.NewVar(pos, v.pkg, name, typ)
	def = syntax.NewName(pos, name)
	v.info.Defs[def] = obj
	return def, v.use(pos, obj, typ)
}

func (v soppoLowerer) use(pos syntax.Pos, obj types2.Object, typ types2.Type) *syntax.Name {
	name := syntax.NewName(pos, obj.Name())
	name.SetTypeInfo(tryValueInfo(typ))
	v.info.Uses[name] = obj
	return name
}

func tryValueInfo(typ types2.Type) syntax.TypeAndValue {
	tv := syntax.TypeAndValue{Type: typ}
	tv.SetIsValue()
	return tv
}

func tryList(pos syntax.Pos, exprs []syntax.Expr) syntax.Expr {
	if len(exprs) == 1 {
		return exprs[0]
	}
	list := &syntax.ListExpr{ElemList: exprs}
	list.SetPos(pos)
	return list
}
