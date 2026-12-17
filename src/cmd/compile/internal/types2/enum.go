// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
	"strings"
)

// Unit enums are named structs with a single hidden uint32 discriminator.
// Its name records the variants (in ordinal order), so their identities survive
// ordinary Go export data and conversions cannot erase the variant set as they
// can with struct tags. The first variant has discriminator zero.
const enumFieldPrefix = "#soppoEnum:"

func (check *Checker) enumType(e *syntax.EnumType, def *TypeName) Type {
	if def == nil {
		check.error(e, BadDecl, "enum requires a named type declaration")
		return Typ[Invalid]
	}
	if len(e.Variants) == 0 {
		check.error(e, BadDecl, "enum must have at least one variant")
		return Typ[Invalid]
	}

	names := make([]string, len(e.Variants))
	seen := make(map[string]*syntax.Name, len(names))
	valid := true
	for i, variant := range e.Variants {
		name := variant.Value
		if name == "_" {
			check.error(variant, BadDecl, "enum variant cannot be blank")
			valid = false
		} else if prev := seen[name]; prev != nil {
			err := check.newError(DuplicateDecl)
			err.addf(variant, "duplicate enum variant %s", name)
			err.addf(prev, "previous variant")
			err.report()
			valid = false
		}
		seen[name] = variant
		names[i] = name
	}
	if !valid {
		return Typ[Invalid]
	}
	field := NewField(e.Pos(), check.pkg, enumFieldPrefix+strings.Join(names, ","), Typ[Uint32], false)
	return NewStruct([]*Var{field}, nil)
}

func enumField(s *Struct) *Var {
	if s.NumFields() == 1 {
		f := s.Field(0)
		if strings.HasPrefix(f.Name(), enumFieldPrefix) && f.Type() == Typ[Uint32] {
			return f
		}
	}
	return nil
}

func enumVariants(t Type) ([]string, *Package) {
	if s, ok := t.Underlying().(*Struct); ok {
		if f := enumField(s); f != nil {
			return strings.Split(f.Name()[len(enumFieldPrefix):], ","), f.Pkg()
		}
	}
	return nil, nil
}

// enumSelector resolves Type.Variant in a Soppo source file. Ordinary method
// expressions remain available when the name is not a variant.
func (check *Checker) enumSelector(x *operand, e *syntax.SelectorExpr) bool {
	base := e.Pos().FileBase()
	if base == nil || !strings.HasSuffix(base.Filename(), ".sop") {
		return false
	}
	names, pkg := enumVariants(x.typ())
	for i, name := range names {
		if e.Sel.Value == name {
			if pkg != check.pkg && !isExported(name) {
				check.errorf(e.Sel, UnexportedName, "cannot refer to unexported enum variant %s", name)
				x.invalidate()
			} else {
				e.EnumVariant = i + 1
				x.mode_ = value
			}
			x.expr = e
			return true
		}
	}
	return false
}

// matchStmt checks unit-variant patterns and verifies coverage. Patterns never
// have side effects: the compiler can lower a fully covered match to a switch
// with its last arm as the default.
func (check *Checker) matchStmt(ctxt stmtContext, s *syntax.SwitchStmt) {
	var tag operand
	var names []string
	if s.Tag != nil {
		check.expr(nil, &tag, s.Tag)
		if tag.isValid() {
			names, _ = enumVariants(tag.typ())
			if len(names) == 0 {
				check.error(s.Tag, InvalidExprSwitch, "match requires a unit enum expression")
			}
		}
	}
	check.multipleSwitchDefaults(s.Body)

	seen := make([]syntax.Expr, len(names))
	valid := len(names) != 0
	hasDefault := false
	for _, clause := range s.Body {
		if clause == nil {
			continue
		}
		if clause.Cases == nil {
			hasDefault = true
		}
		for _, pattern := range syntax.UnpackListExpr(clause.Cases) {
			var x operand
			check.expr(nil, &x, pattern)
			if !x.isValid() || len(names) == 0 {
				valid = false
				continue
			}
			sel, _ := syntax.Unparen(pattern).(*syntax.SelectorExpr)
			if sel == nil || sel.EnumVariant == 0 || !Identical(tag.typ(), x.typ()) {
				check.errorf(pattern, InvalidExprSwitch, "match case must be a variant of %s", tag.typ())
				valid = false
				continue
			}
			i := sel.EnumVariant - 1
			if prev := seen[i]; prev != nil {
				err := check.newError(DuplicateCase)
				err.addf(pattern, "duplicate match case for %s", names[i])
				err.addf(prev, "previous case")
				err.report()
				valid = false
			}
			seen[i] = pattern
		}
		check.openScope(clause, "match case")
		check.stmtList(ctxt, clause.Body)
		check.closeScope()
	}
	if valid && !hasDefault {
		var missing []string
		for i, pattern := range seen {
			if pattern == nil {
				missing = append(missing, names[i])
			}
		}
		if len(missing) != 0 {
			check.errorf(s, InvalidExprSwitch, "non-exhaustive match: missing variants %s", strings.Join(missing, ", "))
		}
	}
}
