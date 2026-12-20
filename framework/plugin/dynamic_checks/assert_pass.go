package dynamicchecks

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"

	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
)

func applyAssertPass(astData *data.ASTData) bool {
	modified := false
	pkg := resolveAssertionTypes(astData)

	ast.Inspect(astData.File, func(n ast.Node) bool {
		funcDecl, ok := n.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			return true
		}
		if applyAssertsToFunc(astData, funcDecl, pkg) {
			modified = true
		}
		return false
	})

	return modified
}

// Resolve local types for \let before inserting checks.
func resolveAssertionTypes(astData *data.ASTData) *types.Package {
	if astData.Spec == nil {
		return nil
	}
	for _, a := range astData.Spec.Asserts {
		hasLet := false
		specir.Walk(a.Assertion.Expr, func(e specir.Expr) bool {
			if _, ok := e.(*specir.ExprLet); ok {
				hasLet = true
			}
			return !hasLet
		})
		if hasLet {
			// A single file may lack declarations from the rest of the package.
			config := types.Config{Error: func(error) {}}
			pkg, _ := config.Check(astData.File.Name.Name, astData.FileSet, []*ast.File{astData.File}, nil)
			return pkg
		}
	}
	return nil
}

func (c *contractConverter) withLocalVarTypes(pkg *types.Package, scopePos, pos token.Pos, expr specir.Expr) *contractConverter {
	if pkg == nil {
		return c
	}
	scope := pkg.Scope().Innermost(scopePos)
	if scope == nil {
		return c
	}
	local := *c
	local.varTypes = maps.Clone(c.varTypes)
	specir.Walk(expr, func(e specir.Expr) bool {
		if v, ok := e.(*specir.ExprVar); ok {
			_, obj := scope.LookupParent(v.Name, pos)
			if variable, ok := obj.(*types.Var); ok {
				name := types.TypeString(variable.Type(), types.RelativeTo(pkg))
				if typ, err := parser.ParseExpr(name); err == nil {
					local.varTypes[v.Name] = typ
				}
			}
		}
		return true
	})
	return &local
}

func applyAssertsToFunc(astData *data.ASTData, funcDecl *ast.FuncDecl, pkg *types.Package) bool {
	conv := newContractConverter()
	conv.SetFuncVarTypes(funcDecl)
	hasAsserts := false

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		if info := astData.TryGetNodeInfo(n); info != nil {
			for _, assert := range info.Asserts {
				hasAsserts = true
				conv.CollectOld(assert.Assertion.Expr)
			}
		}
		return true
	})
	if !hasAsserts {
		return false
	}

	var snapshots []ast.Stmt
	for _, oldInfo := range conv.GetOldVars() {
		snapshots = append(snapshots, &ast.AssignStmt{
			Lhs: []ast.Expr{&ast.Ident{Name: oldInfo.name}},
			Tok: token.DEFINE,
			Rhs: []ast.Expr{conv.OldSnapshotExpr(oldInfo)},
		})
		oldInfo.isDeclared = true
	}
	funcDecl.Body.List = append(snapshots, funcDecl.Body.List...)

	file := astData.FileSet.File(funcDecl.Pos())
	appendAsserts := func(list []ast.Stmt, node ast.Stmt, trailing bool) []ast.Stmt {
		info := astData.TryGetNodeInfo(node)
		if info == nil {
			return list
		}
		// A block can have both assertions before its opening brace and
		// assertions inside it just before the closing brace.
		offset := file.Offset(node.Pos())
		for _, assert := range info.Asserts {
			if (assert.Span.Start > offset) != trailing {
				continue
			}
			pos := file.Pos(assert.Span.Start)
			scopePos := pos
			if trailing {
				// A trailing comment can lie past the end of a case clause's
				// Go scope. Look up names in the owner at the assertion position.
				scopePos = node.Pos()
			}
			expr := assert.Assertion.Expr
			condition := conv.withLocalVarTypes(pkg, scopePos, pos, expr).Convert(expr)
			check := createCheckCall(condition, "assertion", assert.Assertion.Label, assert.StartPos)
			list = append(list, &ast.ExprStmt{X: check})
		}
		return list
	}

	insertAsserts := func(owner ast.Stmt, list []ast.Stmt) []ast.Stmt {
		newList := make([]ast.Stmt, 0, len(list))
		for _, stmt := range list {
			newList = appendAsserts(newList, stmt, false)
			newList = append(newList, stmt)
		}
		return appendAsserts(newList, owner, true)
	}

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.BlockStmt:
			stmt.List = insertAsserts(stmt, stmt.List)
		case *ast.CaseClause:
			stmt.Body = insertAsserts(stmt, stmt.Body)
		case *ast.CommClause:
			stmt.Body = insertAsserts(stmt, stmt.Body)
		}
		return true
	})

	return true
}
