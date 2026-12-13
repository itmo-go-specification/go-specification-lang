package dynamicchecks

import (
	"go/ast"
	"go/token"

	"gpma/framework/data"
)

func applyAssertPass(astData *data.ASTData) bool {
	modified := false

	ast.Inspect(astData.File, func(n ast.Node) bool {
		funcDecl, ok := n.(*ast.FuncDecl)
		if !ok || funcDecl.Body == nil {
			return true
		}
		if applyAssertsToFunc(astData, funcDecl) {
			modified = true
		}
		return false
	})

	return modified
}

func applyAssertsToFunc(astData *data.ASTData, funcDecl *ast.FuncDecl) bool {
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

	appendAsserts := func(list []ast.Stmt, node ast.Stmt, trailing bool) []ast.Stmt {
		info := astData.TryGetNodeInfo(node)
		if info == nil {
			return list
		}
		// A block can have both assertions before its opening brace and
		// assertions inside it just before the closing brace.
		offset := astData.FileSet.Position(node.Pos()).Offset
		for _, assert := range info.Asserts {
			if (assert.Span.Start > offset) != trailing {
				continue
			}
			condition := conv.Convert(assert.Assertion.Expr)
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
