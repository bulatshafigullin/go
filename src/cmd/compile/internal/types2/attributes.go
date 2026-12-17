// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	"go/constant"
	. "internal/types/errors"
	"strings"
)

// mustUseMarker has an exported but unspellable name. It travels with normal
// export data without changing function type identity or the export format.
func mustUseMarker(fn *Func) string {
	name := fn.Name()
	if recv := fn.Signature().Recv(); recv != nil {
		t, _ := deref(recv.Type())
		named, ok := Unalias(t).(*Named)
		if !ok {
			return ""
		}
		name = named.Obj().Name() + "." + name
	}
	return "Soppo$MustUse$" + name
}

// ExportMustUse makes a checked function's attribute visible to Soppo callers
// that import its package. This adds no runtime object.
func ExportMustUse(fn *Func) {
	if fn.Exported() {
		if marker := mustUseMarker(fn); marker != "" {
			pkg := fn.Pkg()
			pkg.Scope().Insert(NewConst(fn.Pos(), pkg, marker, Typ[UntypedInt], constant.MakeInt64(1)))
		}
	}
}

func (check *Checker) checkMustUseCall(expr syntax.Expr) {
	call, ok := syntax.Unparen(expr).(*syntax.CallExpr)
	if !ok {
		return
	}
	base := call.Pos().FileBase()
	if base == nil || !strings.HasSuffix(base.Filename(), ".sop") {
		return
	}

	fun := syntax.Unparen(call.Fun)
	if inst, ok := fun.(*syntax.IndexExpr); ok {
		fun = syntax.Unparen(inst.X)
	}
	var fn *Func
	switch fun := fun.(type) {
	case *syntax.Name:
		fn, _ = check.lookup(fun.Value).(*Func)
	case *syntax.SelectorExpr:
		fn, _ = check.Uses[fun.Sel].(*Func)
	}
	if fn == nil || fn.Pkg() == nil {
		return
	}
	fn = fn.Origin()
	if check.mustUseFuncs[fn] || fn.Pkg() != check.pkg && fn.Pkg().Scope().Lookup(mustUseMarker(fn)) != nil {
		check.errorf(call, UnusedResults, "unused result of [MustUse] function %s", fn.Name())
	}
}
