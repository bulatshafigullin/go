// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/base"
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
	"strconv"
)

const soppoRuntimePath = "github.com/halcyonnouveau/soppo/runtime"

// prepareSoppoAttributes turns typed attributes into ordinary calls in a
// synthetic init, in the same file scope as the annotation. This lets the Go
// checker validate literals, resolve imports, and handle initialization as
// usual. [MustUse] needs no runtime registration.
func prepareSoppoAttributes(m posMap, files []*syntax.File) []*syntax.CompositeLit {
	var literals []*syntax.CompositeLit
	for _, file := range files {
		if !file.HasAttributes {
			continue
		}
		runtimeName := attributeRuntimeName(file)
		body := new(syntax.BlockStmt)
		body.Rbrace = file.EOF
		report := func(pos syntax.Pos, text string) {
			base.ErrorfAt(m.makeXPos(pos), 0, "%s", text)
		}
		register := func(decl, field string, fn *syntax.FuncDecl, attrs []syntax.Expr) {
			for _, attr := range attrs {
				pos := attr.Pos()
				x := syntax.Unparen(attr)
				if name, ok := x.(*syntax.Name); ok && name.Value == "MustUse" {
					switch {
					case fn == nil || len(fn.Type.ResultList) == 0 || fn.Name.Value == "_":
						report(pos, "[MustUse] requires a function or method with results")
					case fn.MustUse:
						report(pos, "duplicate [MustUse] attribute")
					default:
						fn.MustUse = true
					}
					continue
				}
				if decl == "" || decl == "_" || field == "_" {
					report(pos, "attribute requires a named declaration or field")
					continue
				}
				lit, ok := x.(*syntax.CompositeLit)
				if !ok {
					switch x.(type) {
					case *syntax.Name, *syntax.SelectorExpr, *syntax.IndexExpr:
						lit = &syntax.CompositeLit{Type: x, Rbrace: pos}
						lit.SetPos(pos)
					default:
						report(pos, "attribute must name a struct type or provide a struct literal")
						continue
					}
				}
				if runtimeName == "" {
					report(pos, "typed attributes require a named import of "+strconv.Quote(soppoRuntimePath)+" in this file")
					continue
				}
				stm := attributeRegistration(pos, runtimeName, file.PkgName.Value+"."+decl, field, lit)
				body.List = append(body.List, stm)
				literals = append(literals, lit)
			}
		}

		for _, decl := range file.DeclList {
			switch d := decl.(type) {
			case *syntax.FuncDecl:
				name := d.Name.Value
				if d.Recv != nil {
					name = attributeTypeName(d.Recv.Type) + "." + name
				}
				register(name, "", d, d.Attrs)
				d.Attrs = nil
			case *syntax.TypeDecl:
				name := d.Name.Value
				register(name, "", nil, d.Attrs)
				d.Attrs = nil
				switch t := d.Type.(type) {
				case *syntax.StructType:
					for _, field := range t.FieldList {
						if len(field.Attrs) == 0 {
							continue
						}
						fieldName := attributeTypeName(field.Type)
						if field.Name != nil {
							fieldName = field.Name.Value
						}
						if fieldName == "" {
							fieldName = "_"
						}
						register(name, fieldName, nil, field.Attrs)
						field.Attrs = nil
					}
				case *syntax.EnumType:
					for i, attrs := range t.VariantAttrs {
						register(name, t.Variants[i].Value, nil, attrs)
					}
					t.VariantAttrs = nil
				}
			}
		}
		if len(body.List) != 0 {
			pos := body.List[0].Pos()
			body.SetPos(pos)
			sig := new(syntax.FuncType)
			sig.SetPos(pos)
			init := &syntax.FuncDecl{Name: syntax.NewName(pos, "init"), Type: sig, Body: body}
			init.SetPos(pos)
			file.DeclList = append(file.DeclList, init)
		}

		// Do not silently drop annotations on local types or anonymous structs.
		syntax.Inspect(file, func(n syntax.Node) bool {
			switch n := n.(type) {
			case *syntax.TypeDecl:
				if len(n.Attrs) != 0 {
					report(n.Attrs[0].Pos(), "attributes on types require a package-level declaration")
				}
			case *syntax.Field:
				if len(n.Attrs) != 0 {
					report(n.Attrs[0].Pos(), "field attributes require a package-level named struct")
				}
			case *syntax.EnumType:
				for _, attrs := range n.VariantAttrs {
					if len(attrs) != 0 {
						report(attrs[0].Pos(), "variant attributes require a package-level enum")
					}
				}
			}
			return true
		})
	}
	return literals
}

func attributeRuntimeName(file *syntax.File) string {
	for _, decl := range file.DeclList {
		if imp, ok := decl.(*syntax.ImportDecl); ok && imp.Path != nil {
			path, _ := strconv.Unquote(imp.Path.Value)
			if path == soppoRuntimePath {
				if imp.LocalPkgName == nil {
					return "runtime"
				}
				if name := imp.LocalPkgName.Value; name != "." && name != "_" {
					return name
				}
			}
		}
	}
	return ""
}

func attributeTypeName(typ syntax.Expr) string {
	switch t := syntax.Unparen(typ).(type) {
	case *syntax.Name:
		return t.Value
	case *syntax.SelectorExpr:
		return t.Sel.Value
	case *syntax.Operation:
		if t.Op == syntax.Mul && t.Y == nil {
			return attributeTypeName(t.X)
		}
	case *syntax.IndexExpr:
		return attributeTypeName(t.X)
	}
	return ""
}

func attributeRegistration(pos syntax.Pos, runtimeName, target, field string, lit *syntax.CompositeLit) *syntax.ExprStmt {
	str := func(s string) *syntax.BasicLit {
		lit := &syntax.BasicLit{Kind: syntax.StringLit, Value: strconv.Quote(s)}
		lit.SetPos(pos)
		return lit
	}
	fn := &syntax.SelectorExpr{X: syntax.NewName(pos, runtimeName), Sel: syntax.NewName(pos, "RegisterAttr")}
	fn.SetPos(pos)
	call := &syntax.CallExpr{Fun: fn, ArgList: []syntax.Expr{str(target), str(field), lit}}
	call.SetPos(pos)
	stmt := &syntax.ExprStmt{X: call}
	stmt.SetPos(pos)
	return stmt
}

func validateAttributeTypes(m posMap, literals []*syntax.CompositeLit) {
	for _, lit := range literals {
		if _, ok := lit.GetTypeInfo().Type.Underlying().(*types2.Struct); !ok {
			base.ErrorfAt(m.makeXPos(lit.Pos()), 0, "attribute value must be a struct")
		}
	}
	base.ExitIfErrors()
}

func exportSoppoAttributes(files []*syntax.File, info *types2.Info) {
	for _, file := range files {
		if file.HasAttributes {
			for _, decl := range file.DeclList {
				if fn, ok := decl.(*syntax.FuncDecl); ok && fn.MustUse {
					types2.ExportMustUse(info.Defs[fn.Name].(*types2.Func))
				}
			}
		}
	}
}
