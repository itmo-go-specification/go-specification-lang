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

func lastNonEmptyStmt(node ast.Node) ast.Stmt {
	var list []ast.Stmt
	switch n := node.(type) {
	case *ast.BlockStmt:
		list = n.List
	case *ast.CaseClause:
		list = n.Body
	case *ast.CommClause:
		list = n.Body
	}
	for i := len(list) - 1; i >= 0; i-- {
		if _, empty := list[i].(*ast.EmptyStmt); !empty {
			return list[i]
		}
	}
	return nil
}

// A statement after return or fallthrough can invalidate otherwise valid Go.
// In a function with results, the final statement must also terminate along
// every branch. Follow just those branches, stopping at loops and earlier
// statements where the end of a block can still be reached.
func unreachableBlockEnd(node ast.Node, parents []ast.Node) bool {
	switch lastNonEmptyStmt(node).(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}
	for i := len(parents) - 1; i >= 0; i-- {
		switch parent := parents[i].(type) {
		case *ast.FuncDecl:
			return parent.Type.Results.NumFields() > 0
		case *ast.FuncLit:
			return parent.Type.Results.NumFields() > 0
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			switch node.(type) {
			case *ast.CaseClause, *ast.CommClause:
				// Every clause of a terminating switch or select must terminate.
			default:
				if lastNonEmptyStmt(parent) != node {
					return false
				}
			}
		case *ast.IfStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.LabeledStmt:
			// Termination is required if the enclosing statement must terminate.
		default:
			return false
		}
		node = parents[i]
	}
	return false
}

func applyAssertsToFunc(astData *data.ASTData, funcDecl *ast.FuncDecl, pkg *types.Package) bool {
	conv := newContractConverter()
	conv.SetFuncVarTypes(funcDecl)
	file := astData.FileSet.File(funcDecl.Pos())

	// A block can own assertions both before its opening brace and just
	// before its closing brace. Only collect snapshots for emitted checks.
	type site struct {
		node     ast.Node
		trailing bool
	}
	asserts := make(map[site][]*specir.AssertSpec)
	ast.PreorderStack(funcDecl.Body, []ast.Node{funcDecl}, func(n ast.Node, parents []ast.Node) bool {
		info := astData.TryGetNodeInfo(n)
		if info == nil || len(info.Asserts) == 0 {
			return true
		}
		offset := file.Offset(n.Pos())
		for _, assert := range info.Asserts {
			at := site{node: n, trailing: assert.Span.Start > offset}
			if at.trailing && unreachableBlockEnd(n, parents) {
				continue
			}
			asserts[at] = append(asserts[at], assert)
			conv.CollectOld(assert.Assertion.Expr)
		}
		return true
	})
	if len(asserts) == 0 {
		return false
	}

	if len(conv.oldOrder) > 0 {
		conv.reserveFuncNames(astData, funcDecl)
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

	appendAsserts := func(list []ast.Stmt, node ast.Stmt, trailing bool) []ast.Stmt {
		for _, assert := range asserts[site{node: node, trailing: trailing}] {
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
