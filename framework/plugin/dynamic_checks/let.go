package dynamicchecks

import (
	"go/ast"
	"go/token"

	specir "gpma/framework/gosl/ir"
)

type letScope struct {
	parent exprConverter
	ident  *ast.Ident
	refs   map[*specir.ExprVar]bool
	typ    ast.Expr
}

func newLetScope(conv exprConverter, e *specir.ExprLet) *letScope {
	scope := &letScope{
		parent: conv,
		ident:  ast.NewIdent(e.Name),
		refs:   make(map[*specir.ExprVar]bool),
	}
	scope.collectBoundVarRefs(e.Body)
	if typ := inferredExprType(conv, e.Value); typ != "" {
		scope.typ = ast.NewIdent(typ)
	} else if resolver, ok := conv.(exprTypeResolver); ok {
		scope.typ = resolver.TypeOf(e.Value)
	}
	return scope
}

func (s *letScope) parentConverter() exprConverter { return s.parent }

func (s *letScope) TypeOf(expr specir.Expr) ast.Expr {
	if v, ok := expr.(*specir.ExprVar); ok && s.refs[v] {
		return s.typ
	}
	if resolver, ok := s.parent.(exprTypeResolver); ok {
		return resolver.TypeOf(expr)
	}
	return nil
}

func (s *letScope) Convert(expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprVar:
		if s.refs[e] {
			return s.ident
		}
		return s.parent.Convert(e)
	case *specir.ExprOld:
		if c := findContractConverter(s); c != nil {
			return c.convertOld(s, e)
		}
	case *specir.ExprResult:
		return s.parent.Convert(e)
	}
	return convertExpr(s, expr)
}

func convertLet(conv exprConverter, e *specir.ExprLet) ast.Expr {
	scope := newLetScope(conv, e)
	result := "bool"
	if !e.IsPredicate {
		result = inferredExprType(scope, e.Body)
		if result == "" {
			result = "any"
		}
	}

	body := scope.Convert(e.Body)
	renameIfShadowed(scope.ident, body, "__let_")
	return &ast.CallExpr{Fun: &ast.FuncLit{
		Type: &ast.FuncType{
			Params:  &ast.FieldList{},
			Results: &ast.FieldList{List: []*ast.Field{{Type: ast.NewIdent(result)}}},
		},
		Body: &ast.BlockStmt{List: []ast.Stmt{
			scope.buildBindingStmt(e),
			&ast.ReturnStmt{Results: []ast.Expr{body}},
		}},
	}}
}

func (s *letScope) buildBindingStmt(e *specir.ExprLet) ast.Stmt {
	value := s.parent.Convert(e.Value)
	if len(s.refs) == 0 {
		// Preserve side effects of unused initializers.
		return &ast.AssignStmt{Lhs: []ast.Expr{ast.NewIdent("_")}, Tok: token.ASSIGN, Rhs: []ast.Expr{value}}
	}
	// Keep the literal untyped so it can match the other operand.
	if _, ok := e.Value.(*specir.ExprLiteral); ok && s.needsUntypedConst(e.Body) {
		return &ast.DeclStmt{Decl: &ast.GenDecl{
			Tok:   token.CONST,
			Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{s.ident}, Values: []ast.Expr{value}}},
		}}
	}
	return &ast.AssignStmt{Lhs: []ast.Expr{s.ident}, Tok: token.DEFINE, Rhs: []ast.Expr{value}}
}

func (s *letScope) needsUntypedConst(body specir.Expr) bool {
	mismatch := func(operand, other specir.Expr) bool {
		v, ok := operand.(*specir.ExprVar)
		if !ok || !s.refs[v] {
			return false
		}
		typ := inferredExprType(s, other)
		return typ != "" && typ != inferredExprType(s, v)
	}
	needed := false
	specir.Walk(body, func(e specir.Expr) bool {
		if b, ok := e.(*specir.ExprBinary); ok && !needed {
			needed = mismatch(b.Left, b.Right) || mismatch(b.Right, b.Left)
		}
		return !needed
	})
	return needed
}

func (s *letScope) collectBoundVarRefs(expr specir.Expr) {
	specir.Walk(expr, func(expr specir.Expr) bool {
		switch e := expr.(type) {
		case *specir.ExprVar:
			if e.Name == s.ident.Name {
				s.refs[e] = true
			}
		case *specir.ExprLet:
			if e.Name == s.ident.Name {
				// Only the initializer still sees the outer binding.
				s.collectBoundVarRefs(e.Value)
				return false
			}
		case *specir.ExprQuantifier:
			for _, v := range e.Vars {
				if v.Name == s.ident.Name {
					return false
				}
			}
		}
		return true
	})
}
