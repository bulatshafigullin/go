// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
)

// orderNamedArgs reserves the slots specified by name, then fills the remaining
// slots with positional arguments. A variadic parameter cannot be named.
// Preserve the original argument list for diagnostics, walking and rechecking.
func (check *Checker) orderNamedArgs(call *syntax.CallExpr, sig *Signature) []syntax.Expr {
	params := sig.Params()
	fixed := params.Len()
	if sig.Variadic() {
		fixed--
	}
	ordered := make([]syntax.Expr, fixed, max(fixed, len(call.ArgList)))
	seenNamed := false
	for i, name := range call.ArgNames {
		if name == nil {
			if seenNamed && !sig.Variadic() {
				check.error(call.ArgList[i], InvalidCall, "positional argument after named argument in non-variadic call")
				return nil
			}
			continue
		}
		seenNamed = true
		if call.HasDots && i == len(call.ArgList)-1 {
			check.error(name, InvalidDotDotDot, "cannot use ... with a named argument")
			return nil
		}
		idx := -1
		for j := 0; j < fixed; j++ {
			if name.Value != "_" && params.At(j).Name() == name.Value {
				idx = j
				break
			}
		}
		if idx < 0 {
			check.errorf(name, InvalidCall, "unknown parameter name %s", name.Value)
			return nil
		}
		if ordered[idx] != nil {
			check.errorf(name, InvalidCall, "argument %s provided multiple times", name.Value)
			return nil
		}
		ordered[idx] = call.ArgList[i]
	}

	next := 0
	for i, arg := range call.ArgList {
		if call.ArgNames[i] == nil {
			for next < fixed && ordered[next] != nil {
				next++
			}
			if next < fixed && !(call.HasDots && i == len(call.ArgList)-1) {
				ordered[next] = arg
				next++
			} else {
				ordered = append(ordered, arg)
			}
		}
	}
	for i, arg := range ordered[:fixed] {
		if arg == nil {
			if name := params.At(i).Name(); name != "" && name != "_" {
				check.errorf(call, WrongArgCount, "missing required argument %s", name)
			} else {
				check.errorf(call, WrongArgCount, "missing required argument %d", i+1)
			}
			return nil
		}
	}
	return ordered
}
