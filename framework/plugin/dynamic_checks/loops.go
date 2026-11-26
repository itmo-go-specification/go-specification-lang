package dynamicchecks

import (
	"go/ast"
	"go/token"

	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
)

func applyLoopPass(astData *data.ASTData) bool {
	modified := false
	// One converter for the whole file keeps generated variant names unique
	// when sibling loops place their snapshots in the same block.
	conv := newContractConverter()

	ast.Inspect(astData.File, func(n ast.Node) bool {
		var changed bool
		switch node := n.(type) {
		case *ast.BlockStmt:
			node.List, changed = instrumentLoops(node.List, astData, conv)
		case *ast.CaseClause:
			node.Body, changed = instrumentLoops(node.Body, astData, conv)
		case *ast.CommClause:
			node.Body, changed = instrumentLoops(node.Body, astData, conv)
		}
		modified = modified || changed
		return true
	})

	return modified
}

// instrumentLoops adds loop checks to every annotated loop in stmts. Checks
// that must run before the first iteration are placed in front of the loop
// statement, so they also run when the loop body never executes.
func instrumentLoops(stmts []ast.Stmt, astData *data.ASTData, conv *contractConverter) ([]ast.Stmt, bool) {
	modified := false
	newList := make([]ast.Stmt, 0, len(stmts))
	for _, stmt := range stmts {
		loop := stmt
		if labeled, ok := stmt.(*ast.LabeledStmt); ok {
			loop = labeled.Stmt
		}

		var body *ast.BlockStmt
		switch l := loop.(type) {
		case *ast.ForStmt:
			body = l.Body
		case *ast.RangeStmt:
			body = l.Body
		}
		info := astData.TryGetNodeInfo(loop)
		if body == nil || info == nil || info.LoopSpec == nil {
			newList = append(newList, stmt)
			continue
		}

		checks := generateLoopChecks(info.LoopSpec, conv)
		bodyList, bodyModified := insertLoopChecks(body, checks)
		if len(checks.beginStmts) > 0 {
			if specUsesNames(info.LoopSpec, loopDeclaredNames(loop)) {
				// The spec refers to variables declared by the loop header,
				// which are only in scope inside the loop.
				bodyList = append(append([]ast.Stmt{}, checks.beginStmts...), bodyList...)
			} else {
				newList = append(newList, checks.beginStmts...)
			}
			bodyModified = true
		}
		body.List = bodyList
		modified = modified || bodyModified
		newList = append(newList, stmt)
	}
	return newList, modified
}

// loopDeclaredNames returns the variables declared by a for or range header.
func loopDeclaredNames(loop ast.Stmt) map[string]bool {
	names := make(map[string]bool)
	addIdents := func(exprs ...ast.Expr) {
		for _, expr := range exprs {
			if ident, ok := expr.(*ast.Ident); ok && ident.Name != "_" {
				names[ident.Name] = true
			}
		}
	}
	switch l := loop.(type) {
	case *ast.ForStmt:
		if init, ok := l.Init.(*ast.AssignStmt); ok && init.Tok == token.DEFINE {
			addIdents(init.Lhs...)
		}
	case *ast.RangeStmt:
		if l.Tok == token.DEFINE {
			addIdents(l.Key, l.Value)
		}
	}
	return names
}

func specUsesNames(spec *specir.LoopSpec, names map[string]bool) bool {
	if len(names) == 0 {
		return false
	}
	for _, inv := range spec.Invariants {
		if mentionsVars(inv.Expr, names) {
			return true
		}
	}
	return spec.Variant != nil && mentionsVars(spec.Variant, names)
}

type loopChecks struct {
	beginStmts []ast.Stmt
	endStmts   []ast.Stmt
}

func generateLoopChecks(spec *specir.LoopSpec, conv *contractConverter) *loopChecks {
	result := &loopChecks{}

	for _, inv := range spec.Invariants {
		condition := conv.Convert(inv.Expr)
		checkCall := createCheckCall(condition, "loop invariant", inv.Label, spec.StartPos)
		result.beginStmts = append(result.beginStmts, &ast.ExprStmt{X: checkCall})
	}

	for _, inv := range spec.Invariants {
		condition := conv.Convert(inv.Expr)
		checkCall := createCheckCall(condition, "loop invariant", inv.Label, spec.StartPos)
		result.endStmts = append(result.endStmts, &ast.ExprStmt{X: checkCall})
	}

	if spec.Variant != nil {
		variantExpr := conv.Convert(spec.Variant)

		beforeVarName := "__variant_before_" + conv.newVar()
		result.beginStmts = append(result.beginStmts, &ast.AssignStmt{
			Lhs: []ast.Expr{&ast.Ident{Name: beforeVarName}},
			Tok: token.DEFINE,
			Rhs: []ast.Expr{variantExpr},
		})

		afterVarName := "__variant_after_" + conv.newVar()
		result.endStmts = append(result.endStmts,
			&ast.AssignStmt{
				Lhs: []ast.Expr{&ast.Ident{Name: afterVarName}},
				Tok: token.DEFINE,
				Rhs: []ast.Expr{conv.Convert(spec.Variant)},
			},
			&ast.ExprStmt{
				X: createCheckCall(
					&ast.BinaryExpr{
						X:  &ast.Ident{Name: afterVarName},
						Op: token.LSS,
						Y:  &ast.Ident{Name: beforeVarName},
					},
					"loop variant",
					"",
					spec.StartPos,
				),
			},
			&ast.AssignStmt{
				Lhs: []ast.Expr{&ast.Ident{Name: beforeVarName}},
				Tok: token.ASSIGN,
				Rhs: []ast.Expr{&ast.Ident{Name: afterVarName}},
			},
		)
	}

	return result
}

func insertLoopChecks(body *ast.BlockStmt, checks *loopChecks) (newList []ast.Stmt, modified bool) {
	if body == nil || len(checks.endStmts) == 0 {
		if body == nil {
			return nil, false
		}
		return body.List, false
	}
	newList = insertChecksBeforeContinue(body.List, checks.endStmts)
	newList = append(newList, checks.endStmts...)
	return newList, true
}

func insertChecksBeforeContinue(stmts []ast.Stmt, checks []ast.Stmt) []ast.Stmt {
	result := make([]ast.Stmt, 0, len(stmts)+len(checks))
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.BranchStmt:
			if s.Tok == token.CONTINUE && s.Label == nil {
				result = append(result, checks...)
			}
		case *ast.BlockStmt:
			s.List = insertChecksBeforeContinue(s.List, checks)
		case *ast.IfStmt:
			s.Body.List = insertChecksBeforeContinue(s.Body.List, checks)
			if elseBlock, ok := s.Else.(*ast.BlockStmt); ok {
				elseBlock.List = insertChecksBeforeContinue(elseBlock.List, checks)
			} else if elseIf, ok := s.Else.(*ast.IfStmt); ok {
				insertChecksInIf(elseIf, checks)
			}
		case *ast.SwitchStmt:
			insertChecksInCaseClauses(s.Body.List, checks)
		case *ast.TypeSwitchStmt:
			insertChecksInCaseClauses(s.Body.List, checks)
		case *ast.SelectStmt:
			for _, item := range s.Body.List {
				if clause, ok := item.(*ast.CommClause); ok {
					clause.Body = insertChecksBeforeContinue(clause.Body, checks)
				}
			}
		}
		result = append(result, stmt)
	}
	return result
}

func insertChecksInIf(stmt *ast.IfStmt, checks []ast.Stmt) {
	stmt.Body.List = insertChecksBeforeContinue(stmt.Body.List, checks)
	if elseBlock, ok := stmt.Else.(*ast.BlockStmt); ok {
		elseBlock.List = insertChecksBeforeContinue(elseBlock.List, checks)
	} else if elseIf, ok := stmt.Else.(*ast.IfStmt); ok {
		insertChecksInIf(elseIf, checks)
	}
}

func insertChecksInCaseClauses(items []ast.Stmt, checks []ast.Stmt) {
	for _, item := range items {
		if clause, ok := item.(*ast.CaseClause); ok {
			clause.Body = insertChecksBeforeContinue(clause.Body, checks)
		}
	}
}
