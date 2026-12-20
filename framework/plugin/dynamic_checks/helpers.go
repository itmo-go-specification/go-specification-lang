package dynamicchecks

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"

	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
)

// createCheckCall generates a checks.CheckAt call with the source location
// (file + line from the original annotated .go file).
func createCheckCall(condition ast.Expr, prefix, label string, srcPos specir.Position) *ast.CallExpr {
	var message string
	if label != "" {
		message = fmt.Sprintf(`"%s: %s"`, prefix, label)
	} else {
		message = fmt.Sprintf(`"%s"`, prefix)
	}

	// checks.CheckAt(condition, "original.go", 42, "precondition")
	return &ast.CallExpr{
		Fun: &ast.Ident{Name: "checks.CheckAt"},
		Args: []ast.Expr{
			condition,
			&ast.BasicLit{Kind: token.STRING, Value: fmt.Sprintf(`"%s"`, srcPos.File)},
			&ast.BasicLit{Kind: token.INT, Value: fmt.Sprintf(`%d`, srcPos.Line)},
			&ast.BasicLit{Kind: token.STRING, Value: message},
		},
	}
}

// resultInfo holds metadata about a single return value.
type resultInfo struct {
	name    string   // variable name to use in generated code
	typ     ast.Expr // Go type expression
	isNamed bool     // true if the name comes from the source (not generated)
}

// collectResultInfos keeps result positions independent of generated name suffixes.
func collectResultInfos(astData *data.ASTData, funcDecl *ast.FuncDecl) []resultInfo {
	if funcDecl.Type.Results == nil {
		return nil
	}

	var infos []resultInfo
	allNamed := true
	for _, field := range funcDecl.Type.Results.List {
		if len(field.Names) == 0 {
			allNamed = false
			infos = append(infos, resultInfo{typ: field.Type})
			continue
		}
		for _, name := range field.Names {
			infos = append(infos, resultInfo{name: name.Name, typ: field.Type, isNamed: true})
		}
	}
	if allNamed {
		return infos
	}

	used := usedResultNames(astData, funcDecl)
	for i, suffix := 0, 0; i < len(infos); suffix++ {
		name := resultVarName(suffix)
		if !used[name] {
			infos[i] = resultInfo{name: name, typ: infos[i].typ}
			i++
		}
	}
	return infos
}

// The front end can store a whole expression such as *__result_0 in ExprVar.
var resultNamePattern = regexp.MustCompile(`\b__result_[0-9]+\b`)

// Specifications can reference names that never appear in the Go AST.
// Only reserve names from this function and the annotations bound to it.
func usedResultNames(astData *data.ASTData, funcDecl *ast.FuncDecl) map[string]bool {
	used := make(map[string]bool)
	reserve := func(name string) {
		if strings.HasPrefix(name, "__result_") {
			used[name] = true
		}
	}
	visit := func(expr specir.Expr) bool {
		switch e := expr.(type) {
		case *specir.ExprVar:
			for _, name := range resultNamePattern.FindAllString(e.Name, -1) {
				used[name] = true
			}
		case *specir.ExprCall:
			reserve(e.Name)
		case *specir.ExprCast:
			reserve(e.Type.Name)
		case *specir.ExprLet:
			reserve(e.Name)
		case *specir.ExprQuantifier:
			for _, v := range e.Vars {
				reserve(v.Name)
			}
		}
		return true
	}
	clauses := func(assigns specir.LocationSet, groups ...[]specir.NamedPredicate) {
		for _, name := range assigns.Vars {
			reserve(name)
		}
		for _, group := range groups {
			for _, clause := range group {
				specir.Walk(clause.Expr, visit)
			}
		}
	}
	for node := range ast.Preorder(funcDecl) {
		if id, ok := node.(*ast.Ident); ok {
			reserve(id.Name)
			continue
		}
		info := astData.TryGetNodeInfo(node)
		if info == nil {
			continue
		}
		if c := info.FuncContract; c != nil {
			clauses(c.Assigns, c.Requires, c.Ensures)
			for _, b := range c.Behaviors {
				clauses(b.Assigns, b.Assumes, b.Requires, b.Ensures)
			}
		}
		for _, a := range info.Asserts {
			specir.Walk(a.Assertion.Expr, visit)
		}
		if loop := info.LoopSpec; loop != nil {
			clauses(loop.Assigns, loop.Invariants)
			specir.Walk(loop.Variant, visit)
		}
	}
	return used
}

// resultCount returns the total number of individual return values for a function.
func resultCount(funcDecl *ast.FuncDecl) int {
	return funcDecl.Type.Results.NumFields()
}

// resultVarName returns a candidate name for a temporary.
func resultVarName(i int) string {
	return fmt.Sprintf("__result_%d", i)
}

// createResultDeclarations generates variable declarations for unnamed return values only.
// For named return values, Go already declares them — no var statement is needed.
func createResultDeclarations(infos []resultInfo) []ast.Stmt {
	var stmts []ast.Stmt
	for _, info := range infos {
		if info.isNamed {
			// Named return values are already declared by Go; skip.
			continue
		}
		typ := info.typ
		if typ == nil {
			typ = &ast.Ident{Name: "interface{}"}
		}
		stmts = append(stmts, &ast.DeclStmt{
			Decl: &ast.GenDecl{
				Tok: token.VAR,
				Specs: []ast.Spec{
					&ast.ValueSpec{
						Names: []*ast.Ident{{Name: info.name}},
						Type:  typ,
					},
				},
			},
		})
	}
	return stmts
}

// replaceReturnsInBlock rewrites every "return v0, v1, ..." inside block.
//
// For unnamed returns:
//
//	return v0, v1  →  { __result_0, __result_1 = v0, v1; return __result_0, __result_1 }
//
// For named returns:
//
//	return v0, v1  →  { name0, name1 = v0, v1; return }
//
// Empty returns (bare "return") are left unchanged in both cases.
func replaceReturnsInBlock(block *ast.BlockStmt, infos []resultInfo) {
	for i, stmt := range block.List {
		if ret, ok := stmt.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
			block.List[i] = createResultReturnBlock(ret, infos)
		} else {
			replaceReturnsInNestedBlocks(stmt, infos)
		}
	}
}

func replaceReturnsInNestedBlocks(stmt ast.Stmt, infos []resultInfo) {
	switch s := stmt.(type) {
	case *ast.IfStmt:
		if s.Body != nil {
			replaceReturnsInBlock(s.Body, infos)
		}
		if s.Else != nil {
			switch els := s.Else.(type) {
			case *ast.BlockStmt:
				replaceReturnsInBlock(els, infos)
			case *ast.IfStmt:
				replaceReturnsInNestedBlocks(els, infos)
			}
		}
	case *ast.ForStmt:
		if s.Body != nil {
			replaceReturnsInBlock(s.Body, infos)
		}
	case *ast.RangeStmt:
		if s.Body != nil {
			replaceReturnsInBlock(s.Body, infos)
		}
	case *ast.SwitchStmt:
		for _, caseBlock := range s.Body.List {
			if cc, ok := caseBlock.(*ast.CaseClause); ok {
				replaceReturnsInBlock(&ast.BlockStmt{List: cc.Body}, infos)
			}
		}
	case *ast.TypeSwitchStmt:
		for _, caseBlock := range s.Body.List {
			if cc, ok := caseBlock.(*ast.CaseClause); ok {
				replaceReturnsInBlock(&ast.BlockStmt{List: cc.Body}, infos)
			}
		}
	case *ast.SelectStmt:
		for _, comm := range s.Body.List {
			if cc, ok := comm.(*ast.CommClause); ok {
				replaceReturnsInBlock(&ast.BlockStmt{List: cc.Body}, infos)
			}
		}
	case *ast.BlockStmt:
		replaceReturnsInBlock(s, infos)
	}
}

// createResultReturnBlock assigns all results at once before returning.
func createResultReturnBlock(ret *ast.ReturnStmt, infos []resultInfo) *ast.BlockStmt {
	n := len(infos)
	stmts := make([]ast.Stmt, 0, 2)

	// Keep the original return expressions in a single assignment. Besides
	// preserving Go's simultaneous-assignment semantics (return b, a), this is
	// required for a single call that yields all return values (return pair()).
	lhs := make([]ast.Expr, n)
	for i := range infos {
		lhs[i] = &ast.Ident{Name: infos[i].name}
	}
	stmts = append(stmts, &ast.AssignStmt{
		Lhs: lhs,
		Tok: token.ASSIGN,
		Rhs: ret.Results,
	})

	// Build the return statement.
	allNamed := n > 0 && infos[0].isNamed
	if allNamed {
		// Named returns: bare "return" — Go returns the named variables.
		stmts = append(stmts, &ast.ReturnStmt{})
	} else {
		// Unnamed returns: explicit "return __result_0, __result_1, ..."
		retExprs := make([]ast.Expr, n)
		for i := 0; i < n; i++ {
			retExprs[i] = &ast.Ident{Name: infos[i].name}
		}
		stmts = append(stmts, &ast.ReturnStmt{Results: retExprs})
	}

	return &ast.BlockStmt{List: stmts}
}
