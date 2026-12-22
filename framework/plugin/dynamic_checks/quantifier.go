package dynamicchecks

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"

	specir "gpma/framework/gosl/ir"
)

// Check any conditions left after extracting bounds in the innermost loop.
func convertQuantifier(conv exprConverter, q *specir.ExprQuantifier) ast.Expr {
	if len(q.Vars) == 0 {
		panic("quantifier: at least one bound variable is required")
	}
	guard := q.Body
	var predicate specir.Expr
	switch q.Kind {
	case specir.QuantifierForall:
		impl, ok := q.Body.(*specir.ExprBinary)
		if !ok || impl.Op != specir.OpImplies {
			panic("\\forall: expected (bounds) ==> predicate")
		}
		guard, predicate = impl.Left, impl.Right
	case specir.QuantifierExists:
		// Bounds and predicate form a single conjunction.
	default:
		panic(fmt.Sprintf("quantifier: unknown kind %v", q.Kind))
	}

	scope := &quantifierScope{parent: conv, indices: make(map[string]*rangeInfo, len(q.Vars))}
	ranges, remaining := scope.extractRanges(q.Vars, flattenAnd(guard))
	forall := q.Kind == specir.QuantifierForall
	if forall {
		if remaining != nil {
			predicate = &specir.ExprBinary{Op: specir.OpImplies, Left: remaining, Right: predicate}
		}
	} else {
		predicate = remaining
		if predicate == nil {
			predicate = &specir.ExprLiteral{Kind: specir.LitBool, Bool: true}
		}
	}
	cond := scope.Convert(predicate)
	scope.inferLiteralBounds(cond)
	result := buildQuantifierIIFE(ranges, cond, forall)
	for _, r := range ranges {
		renameIfShadowed(r.ident, result, "__quant_")
	}
	return result
}

type rangeInfo struct {
	ident     *ast.Ident
	typ       ast.Expr
	lo        ast.Expr
	hi        ast.Expr
	inclusive bool
}

// Reuse each index identifier in bounds, predicates and snapshots.
type quantifierScope struct {
	parent  exprConverter
	indices map[string]*rangeInfo
}

func (s *quantifierScope) parentConverter() exprConverter { return s.parent }

func (s *quantifierScope) Convert(expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprVar:
		if index := s.indices[e.Name]; index != nil {
			return index.ident
		}
		return s.parent.Convert(e)
	case *specir.ExprResult:
		return s.parent.Convert(e)
	case *specir.ExprOld:
		if c := findContractConverter(s); c != nil {
			return c.convertOld(s, e)
		}
		return s.parent.Convert(e)
	default:
		return convertExpr(s, expr)
	}
}

type exprTypeResolver interface {
	TypeOf(specir.Expr) ast.Expr
}

func binaryOperandType(resolver exprTypeResolver, expr *specir.ExprBinary) ast.Expr {
	left := resolver.TypeOf(expr.Left)
	if left != nil || expr.Op == specir.OpShl || expr.Op == specir.OpShr {
		return left
	}
	return resolver.TypeOf(expr.Right)
}

func (s *quantifierScope) TypeOf(expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprVar:
		if index := s.indices[e.Name]; index != nil {
			return index.typ
		}
	case *specir.ExprUnary:
		return s.TypeOf(e.Expr)
	case *specir.ExprBinary:
		return binaryOperandType(s, e)
	}
	if resolver, ok := s.parent.(exprTypeResolver); ok {
		return resolver.TypeOf(expr)
	}
	return nil
}

// convertRangeBounds makes an untyped logical integer bound use the Go type
// of the opposite bound. This lets a loop compared with int32/int64/etc infer
// the same type instead of defaulting its initializer to int.
func convertRangeBounds(conv exprConverter, lo, hi specir.Expr) (ast.Expr, ast.Expr, ast.Expr) {
	convertedLo := conv.Convert(lo)
	convertedHi := conv.Convert(hi)
	resolver, ok := conv.(exprTypeResolver)
	if !ok {
		return convertedLo, convertedHi, nil
	}

	typ := resolver.TypeOf(lo)
	if typ == nil {
		typ = resolver.TypeOf(hi)
		if typ != nil {
			convertedLo = &ast.CallExpr{Fun: typ, Args: []ast.Expr{convertedLo}}
		}
	}
	return convertedLo, convertedHi, typ
}

// Propagate index types through expressions such as i + j == 1 && j + k == 2.
func (s *quantifierScope) inferLiteralBounds(predicate ast.Expr) {
	if len(s.indices) < 2 {
		return
	}
	for changed := true; changed; {
		changed = false
		ast.Inspect(predicate, func(n ast.Node) bool {
			bin, ok := n.(*ast.BinaryExpr)
			if !ok {
				return true
			}
			switch bin.Op {
			case token.LAND, token.LOR, token.SHL, token.SHR:
				return true
			}
			indices := append(s.indexOperands(bin.X), s.indexOperands(bin.Y)...)
			typed := slices.IndexFunc(indices, func(r *rangeInfo) bool { return r.typ != nil })
			if typed < 0 {
				return true
			}
			for _, r := range indices {
				_, literalLo := r.lo.(*ast.BasicLit)
				_, literalHi := r.hi.(*ast.BasicLit)
				if r.typ == nil && literalLo && literalHi {
					r.typ = indices[typed].typ
					r.lo = &ast.CallExpr{Fun: r.typ, Args: []ast.Expr{r.lo}}
					changed = true
				}
			}
			return true
		})
	}
}

// The type of a[i] or f(i) does not determine the type of i.
func (s *quantifierScope) indexOperands(expr ast.Expr) []*rangeInfo {
	switch e := expr.(type) {
	case *ast.Ident:
		if r := s.indices[e.Name]; r != nil && r.ident == e {
			return []*rangeInfo{r}
		}
	case *ast.ParenExpr:
		return s.indexOperands(e.X)
	case *ast.UnaryExpr:
		return s.indexOperands(e.X)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.AND, token.OR, token.XOR:
			return append(s.indexOperands(e.X), s.indexOperands(e.Y)...)
		}
	}
	return nil
}

// Keep declaration order unless a bound depends on a later index.
func (s *quantifierScope) extractRanges(vars []specir.BoundVar, terms []specir.Expr) ([]*rangeInfo, specir.Expr) {
	pending := make(map[string]bool, len(vars))
	for _, v := range vars {
		if v.Type.Kind != specir.TypeInteger {
			panic(fmt.Sprintf("quantifier: only 'integer' bound variable type is supported, got %v", v.Type))
		}
		if pending[v.Name] {
			panic(fmt.Sprintf("quantifier: duplicate bound variable %q", v.Name))
		}
		pending[v.Name] = true
	}

	ranges := make([]*rangeInfo, 0, len(vars))
nextRange:
	for len(pending) > 0 {
		var missing string
		for _, v := range vars {
			if !pending[v.Name] {
				continue
			}
			lo, hi, inclusive, rest := splitBounds(terms, v.Name, pending)
			if lo == nil || hi == nil {
				missing = v.Name
				continue
			}
			r := &rangeInfo{ident: ast.NewIdent(v.Name), inclusive: inclusive}
			r.lo, r.hi, r.typ = convertRangeBounds(s, lo, hi)
			s.indices[v.Name] = r
			ranges = append(ranges, r)
			terms = rest
			delete(pending, v.Name)
			continue nextRange
		}
		panic(fmt.Sprintf("quantifier: cannot infer loop range for variable %q: explicit lower and upper bounds are required", missing))
	}
	return ranges, joinAnd(terms)
}

// Keep unused conditions in their original order.
func splitBounds(terms []specir.Expr, varName string, pending map[string]bool) (lo, hi specir.Expr, inclusive bool, remaining []specir.Expr) {
	for _, term := range terms {
		if lo == nil {
			if bound := extractLowerBound(term, varName); bound != nil && !mentionsVars(bound, pending) {
				lo = bound
				continue
			}
		}
		if hi == nil {
			if bound, boundInclusive := extractUpperBound(term, varName); bound != nil && !mentionsVars(bound, pending) {
				hi, inclusive = bound, boundInclusive
				continue
			}
		}
		remaining = append(remaining, term)
	}
	return lo, hi, inclusive, remaining
}

func flattenAnd(expr specir.Expr) []specir.Expr {
	if and, ok := expr.(*specir.ExprBinary); ok && and.Op == specir.OpAnd {
		return append(flattenAnd(and.Left), flattenAnd(and.Right)...)
	}
	return []specir.Expr{expr}
}

func joinAnd(exprs []specir.Expr) specir.Expr {
	if len(exprs) == 0 {
		return nil
	}
	result := exprs[0]
	for _, expr := range exprs[1:] {
		result = &specir.ExprBinary{Op: specir.OpAnd, Left: result, Right: expr}
	}
	return result
}

// extractBounds tries to parse a guard expression of the form:
//
//	lo <= i && i < hi
//	lo <= i && i <= hi
//
// Returns (lo, hi, inclusive) as IR Expr nodes, or nil bounds if the pattern is not matched.
func extractBounds(guard specir.Expr, varName string) (lo, hi specir.Expr, inclusive bool) {
	loExpr, hiExpr, inclusive, _ := splitBounds(flattenAnd(guard), varName, nil)
	if loExpr != nil && hiExpr != nil {
		return loExpr, hiExpr, inclusive
	}

	return nil, nil, false
}

// extractLowerBound matches  lo <= i  or  i >= lo.
func extractLowerBound(expr specir.Expr, varName string) specir.Expr {
	bin, ok := expr.(*specir.ExprBinary)
	if !ok {
		return nil
	}
	if bin.Op == specir.OpLe {
		if isVar(bin.Right, varName) {
			return bin.Left
		}
	}
	if bin.Op == specir.OpGe && isVar(bin.Left, varName) {
		return bin.Right
	}
	return nil
}

// extractUpperBound matches i < hi, i <= hi, hi > i or hi >= i and reports
// whether the bound is inclusive.
func extractUpperBound(expr specir.Expr, varName string) (specir.Expr, bool) {
	bin, ok := expr.(*specir.ExprBinary)
	if !ok {
		return nil, false
	}
	switch bin.Op {
	case specir.OpLt:
		// i < hi
		if isVar(bin.Left, varName) {
			return bin.Right, false
		}
	case specir.OpLe:
		if isVar(bin.Left, varName) {
			return bin.Right, true
		}
	case specir.OpGt:
		// hi > i
		if isVar(bin.Right, varName) {
			return bin.Left, false
		}
	case specir.OpGe:
		// hi >= i
		if isVar(bin.Right, varName) {
			return bin.Left, true
		}
	}
	return nil, false
}

func isVar(expr specir.Expr, name string) bool {
	v, ok := expr.(*specir.ExprVar)
	return ok && v.Name == name
}

// buildQuantifierIIFE builds the IIFE for both forall and exists.
//
// forall=true:
//
//	func() bool { for i:=lo; i<hi; i++ { if !(cond) { return false } }; return true }()
//
// forall=false (exists):
//
//	func() bool { for i:=lo; i<hi; i++ { if cond { return true } }; return false }()
func buildQuantifierIIFE(ranges []*rangeInfo, cond ast.Expr, forall bool) ast.Expr {
	// if-condition and early-return value
	earlyReturn, finalReturn := ast.NewIdent("true"), ast.NewIdent("false")
	if forall {
		// if !(cond) { return false }
		cond = &ast.UnaryExpr{Op: token.NOT, X: &ast.ParenExpr{X: cond}}
		earlyReturn, finalReturn = finalReturn, earlyReturn
	}
	var inner ast.Stmt = &ast.IfStmt{
		Cond: cond,
		Body: &ast.BlockStmt{List: []ast.Stmt{
			&ast.ReturnStmt{Results: []ast.Expr{earlyReturn}},
		}},
	}
	for i := len(ranges) - 1; i >= 0; i-- {
		inner = buildQuantifierLoop(ranges[i], inner)
	}
	funcLit := &ast.FuncLit{
		Type: &ast.FuncType{
			Params: &ast.FieldList{},
			Results: &ast.FieldList{
				List: []*ast.Field{
					{Type: &ast.Ident{Name: "bool"}},
				},
			},
		},
		Body: &ast.BlockStmt{
			List: []ast.Stmt{
				inner,
				&ast.ReturnStmt{Results: []ast.Expr{finalReturn}},
			},
		},
	}

	return &ast.CallExpr{Fun: funcLit}
}

func buildQuantifierLoop(r *rangeInfo, inner ast.Stmt) *ast.ForStmt {
	iVar := r.ident
	comparison := token.LSS
	if r.inclusive {
		comparison = token.LEQ
	}
	forBody := &ast.BlockStmt{List: []ast.Stmt{inner}}
	var loopPost ast.Stmt = &ast.IncDecStmt{X: iVar, Tok: token.INC}
	if r.inclusive {
		// Avoid incrementing the maximum integer value. The explicit break keeps
		// an inclusive range finite without evaluating hi + 1.
		forBody.List = append(forBody.List,
			&ast.IfStmt{
				Cond: &ast.BinaryExpr{X: iVar, Op: token.EQL, Y: r.hi},
				Body: &ast.BlockStmt{List: []ast.Stmt{&ast.BranchStmt{Tok: token.BREAK}}},
			},
			&ast.IncDecStmt{X: iVar, Tok: token.INC},
		)
		loopPost = nil
	}

	return &ast.ForStmt{
		Init: &ast.AssignStmt{
			Lhs: []ast.Expr{iVar},
			Tok: token.DEFINE,
			Rhs: []ast.Expr{r.lo},
		},
		Cond: &ast.BinaryExpr{X: iVar, Op: comparison, Y: r.hi},
		Post: loopPost,
		Body: forBody,
	}
}
