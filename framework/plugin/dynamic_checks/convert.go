package dynamicchecks

import (
	"fmt"
	"go/ast"
	"go/token"
	specir "gpma/framework/gosl/ir"
	"strconv"
	"strings"
)

type exprConverter interface {
	Convert(specir.Expr) ast.Expr
}

// baseConverter translates "pure" IR expressions: literals, variables,
// arithmetic, function calls, and the ternary operator.
// Use for assert and loop invariant contexts where \old and \result are not allowed.
type baseConverter struct{}

func (c *baseConverter) Convert(expr specir.Expr) ast.Expr {
	return convertExpr(c, expr)
}

// contractConverter translates IR expressions in the context of a function contract.
// Extends baseConverter with support for \old and \result.
// Use for requires and ensures clauses.
type contractConverter struct {
	oldVars     map[specir.Expr]*oldVarInfo
	oldOrder    []*oldVarInfo
	oldByName   map[string]*oldVarInfo
	usedNames   map[string]bool
	counter     int
	resultInfos []resultInfo // nil means use __result_N fallback
	varTypes    map[string]ast.Expr
}

type oldVarInfo struct {
	name string
	expr specir.Expr
	// indexed is set when expr is the container of an indexed \old expression
	// whose index depends on a quantifier variable; the index is then applied
	// to the snapshot instead of being evaluated before the quantifier.
	indexed    bool
	isDeclared bool
}

func newContractConverter() *contractConverter {
	return &contractConverter{
		oldVars:   make(map[specir.Expr]*oldVarInfo),
		oldByName: make(map[string]*oldVarInfo),
		usedNames: make(map[string]bool),
		varTypes:  make(map[string]ast.Expr),
	}
}

// SetFuncVarTypes records field types and reserves identifiers that snapshots could shadow.
func (c *contractConverter) SetFuncVarTypes(funcDecl *ast.FuncDecl) {
	ast.Inspect(funcDecl, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			c.usedNames[id.Name] = true
		}
		return true
	})

	collect := func(fields *ast.FieldList) {
		if fields == nil {
			return
		}
		for _, field := range fields.List {
			for _, name := range field.Names {
				c.varTypes[name.Name] = field.Type
			}
		}
	}
	collect(funcDecl.Recv)
	collect(funcDecl.Type.Params)
	collect(funcDecl.Type.Results)
}

// TypeOf returns the Go type of a specification expression when it can be
// derived from a function parameter or named result.
func (c *contractConverter) TypeOf(expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprVar:
		return c.varTypes[e.Name]
	case *specir.ExprUnary:
		return c.TypeOf(e.Expr)
	case *specir.ExprBinary:
		if typ := c.TypeOf(e.Left); typ != nil {
			return typ
		}
		return c.TypeOf(e.Right)
	default:
		return nil
	}
}

func (c *contractConverter) SetResultInfos(infos []resultInfo) {
	c.resultInfos = infos
}

func (c *contractConverter) Convert(expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprOld:
		return c.convertOld(e)
	case *specir.ExprResult:
		// If we have resultInfos (named or unnamed), use the resolved name.
		if c.resultInfos != nil && e.Index >= 0 && e.Index < len(c.resultInfos) {
			return &ast.Ident{Name: c.resultInfos[e.Index].name}
		}
		// Fallback: generate __result_N.
		return &ast.Ident{Name: fmt.Sprintf("__result_%d", e.Index)}
	default:
		return convertExpr(c, expr)
	}
}

func (c *contractConverter) CollectOld(expr specir.Expr) {
	c.collectOld(expr, nil)
}

func (c *contractConverter) collectOld(expr specir.Expr, boundVars map[string]bool) {
	specir.Walk(expr, func(e specir.Expr) bool {
		switch e := e.(type) {
		case *specir.ExprVar:
			c.usedNames[e.Name] = true
		case *specir.ExprCall:
			c.usedNames[e.Name] = true
		case *specir.ExprOld:
			if _, exists := c.oldVars[e.Inner]; exists {
				return false
			}
			snapshot, indexed := oldSnapshotTarget(e.Inner, boundVars)
			info := &oldVarInfo{expr: snapshot, indexed: indexed}
			// Separate occurrences of the same identifier have distinct IR nodes.
			if v, ok := e.Inner.(*specir.ExprVar); ok && token.IsIdentifier(v.Name) {
				if existing := c.oldByName[v.Name]; existing != nil {
					c.oldVars[e.Inner] = existing
					return false
				}
				c.oldByName[v.Name] = info
			}
			c.oldVars[e.Inner] = info
			c.oldOrder = append(c.oldOrder, info)
		case *specir.ExprQuantifier:
			nested := make(map[string]bool, len(boundVars)+len(e.Vars))
			for name := range boundVars {
				nested[name] = true
			}
			for _, variable := range e.Vars {
				nested[variable.Name] = true
				c.usedNames[variable.Name] = true
			}
			c.collectOld(e.Body, nested)
			return false
		}
		return true
	})
}

// oldSnapshotTarget lifts an indexed expression such as a[i], where the index
// refers to a quantifier variable, to its container a, which can be captured
// before the quantifier variable enters scope.
func oldSnapshotTarget(expr specir.Expr, boundVars map[string]bool) (specir.Expr, bool) {
	dependsOnBound := false
	root := expr
	for {
		index, ok := root.(*specir.ExprIndex)
		if !ok {
			break
		}
		if mentionsVars(index.Index, boundVars) {
			dependsOnBound = true
		}
		root = index.Base
	}
	v, ok := root.(*specir.ExprVar)
	if !ok || !dependsOnBound {
		return expr, false
	}
	return v, true
}

func mentionsVars(expr specir.Expr, names map[string]bool) bool {
	found := false
	specir.Walk(expr, func(e specir.Expr) bool {
		if v, ok := e.(*specir.ExprVar); ok && names[v.Name] {
			found = true
		}
		return !found
	})
	return found
}

// replaceIndexRoot rebuilds an index chain with its container replaced by name.
func replaceIndexRoot(expr specir.Expr, name string) specir.Expr {
	index, ok := expr.(*specir.ExprIndex)
	if !ok {
		return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: expr.GetSpan()}, Name: name}
	}
	replaced := *index
	replaced.Base = replaceIndexRoot(index.Base, name)
	return &replaced
}

func (c *contractConverter) GetOldVars() []*oldVarInfo {
	// Allocate names after collecting all clauses, including quantifier binders.
	for _, info := range c.oldOrder {
		if info.name != "" {
			continue
		}
		if v, ok := info.expr.(*specir.ExprVar); ok && !info.indexed && token.IsIdentifier(v.Name) {
			info.name = "__old_" + v.Name
		}
		for info.name == "" || c.usedNames[info.name] {
			info.name = "__old_" + c.newVar()
		}
		c.usedNames[info.name] = true
	}
	return c.oldOrder
}

func (c *contractConverter) OldSnapshotExpr(info *oldVarInfo) ast.Expr {
	source := c.Convert(info.expr)
	v, ok := info.expr.(*specir.ExprVar)
	if !ok {
		return source
	}
	sliceType, ok := c.varTypes[v.Name].(*ast.ArrayType)
	if !ok || sliceType.Len != nil {
		return source
	}
	emptySlice := &ast.CallExpr{
		Fun:  &ast.ArrayType{Elt: sliceType.Elt},
		Args: []ast.Expr{&ast.Ident{Name: "nil"}},
	}
	return &ast.CallExpr{
		Fun:      &ast.Ident{Name: "append"},
		Args:     []ast.Expr{emptySlice, source},
		Ellipsis: token.Pos(1),
	}
}

func (c *contractConverter) newVar() string {
	c.counter++
	return strconv.Itoa(c.counter)
}

func (c *contractConverter) convertOld(old *specir.ExprOld) ast.Expr {
	if info, exists := c.oldVars[old.Inner]; exists && info.isDeclared {
		if info.indexed {
			return c.Convert(replaceIndexRoot(old.Inner, info.name))
		}
		return &ast.Ident{Name: info.name}
	}
	return c.Convert(old.Inner)
}

func convertExpr(conv exprConverter, expr specir.Expr) ast.Expr {
	switch e := expr.(type) {
	case *specir.ExprLiteral:
		return convertLiteral(e)
	case *specir.ExprVar:
		return &ast.Ident{Name: e.Name}
	case *specir.ExprSelector:
		return &ast.SelectorExpr{
			X:   conv.Convert(e.Expr),
			Sel: &ast.Ident{Name: e.Field},
		}
	case *specir.ExprUnary:
		return &ast.UnaryExpr{
			Op: convertUnaryOp(e.Op),
			X:  conv.Convert(e.Expr),
		}
	case *specir.ExprBinary:
		if e.Op == specir.OpXor {
			return &ast.ParenExpr{X: &ast.BinaryExpr{
				X:  conv.Convert(e.Left),
				Op: token.NEQ,
				Y:  conv.Convert(e.Right),
			}}
		}
		if e.Op == specir.OpImplies {
			return &ast.BinaryExpr{
				X:  &ast.UnaryExpr{Op: token.NOT, X: conv.Convert(e.Left)},
				Op: token.LOR,
				Y:  conv.Convert(e.Right),
			}
		}
		return &ast.BinaryExpr{
			X:  conv.Convert(e.Left),
			Op: convertBinaryOp(e.Op),
			Y:  conv.Convert(e.Right),
		}
	case *specir.ExprIndex:
		return &ast.IndexExpr{
			X:     conv.Convert(e.Base),
			Index: conv.Convert(e.Index),
		}
	case *specir.ExprCall:
		return convertCall(conv, e)
	case *specir.ExprConditional:
		return convertConditional(conv, e)
	case *specir.ExprSetMembership:
		return convertSetMembership(conv, e)
	case *specir.ExprSetSubset:
		return convertSetSubset(conv, e)
	case *specir.ExprSet:
		panic("finite set literals are only valid in membership and subset predicates")
	case *specir.ExprQuantifier:
		return convertQuantifier(conv, e)
	case *specir.ExprOld:
		panic(`\old is not valid in this context (only allowed in ensures)`)
	case *specir.ExprResult:
		panic(`\result / \result_N is not valid in this context (only allowed in ensures)`)
	default:
		panic(fmt.Sprintf("unsupported expression type: %T", expr))
	}
}

func convertSetMembership(conv exprConverter, membership *specir.ExprSetMembership) ast.Expr {
	set, ok := membership.Set.(*specir.ExprSet)
	if !ok {
		panic("dynamic_checks only supports membership in finite set literals")
	}
	if len(set.Elements) == 0 {
		return &ast.Ident{Name: "false"}
	}

	var condition ast.Expr
	for _, candidate := range set.Elements {
		equal := &ast.BinaryExpr{
			X:  conv.Convert(membership.Element),
			Op: token.EQL,
			Y:  conv.Convert(candidate),
		}
		if condition == nil {
			condition = equal
		} else {
			condition = &ast.BinaryExpr{X: condition, Op: token.LOR, Y: equal}
		}
	}
	return condition
}

func convertSetSubset(conv exprConverter, subset *specir.ExprSetSubset) ast.Expr {
	left, leftOK := subset.Left.(*specir.ExprSet)
	right, rightOK := subset.Right.(*specir.ExprSet)
	if !leftOK || !rightOK {
		panic("dynamic_checks only supports subset checks between finite set literals")
	}
	if len(left.Elements) == 0 {
		return &ast.Ident{Name: "true"}
	}

	var condition ast.Expr
	for _, element := range left.Elements {
		membership := convertSetMembership(conv, &specir.ExprSetMembership{
			Element: element,
			Set:     right,
		})
		if condition == nil {
			condition = membership
		} else {
			condition = &ast.BinaryExpr{X: condition, Op: token.LAND, Y: membership}
		}
	}
	return condition
}

func convertLiteral(lit *specir.ExprLiteral) ast.Expr {
	switch lit.Kind {
	case specir.LitBool:
		if lit.Bool {
			return &ast.Ident{Name: "true"}
		}
		return &ast.Ident{Name: "false"}
	case specir.LitInteger:
		return &ast.BasicLit{
			Kind:  token.INT,
			Value: fmt.Sprintf("%d", lit.Int),
		}
	case specir.LitReal:
		return &ast.BasicLit{
			Kind:  token.FLOAT,
			Value: formatFloatLit(lit.Real),
		}
	case specir.LitFloat:
		return &ast.BasicLit{
			Kind:  token.FLOAT,
			Value: formatFloatLit(lit.Float),
		}
	case specir.LitString:
		return &ast.BasicLit{
			Kind:  token.STRING,
			Value: fmt.Sprintf(`"%s"`, lit.Str),
		}
	default:
		panic(fmt.Sprintf("unsupported literal kind: %v", lit.Kind))
	}
}

func formatFloatLit(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func convertUnaryOp(op specir.UnaryOp) token.Token {
	switch op {
	case specir.UnaryPlus:
		return token.ADD
	case specir.UnaryMinus:
		return token.SUB
	case specir.UnaryNot:
		return token.NOT
	default:
		return token.ADD
	}
}

func convertBinaryOp(op specir.BinaryOp) token.Token {
	switch op {
	case specir.OpAdd:
		return token.ADD
	case specir.OpSub:
		return token.SUB
	case specir.OpMul:
		return token.MUL
	case specir.OpDiv:
		return token.QUO
	case specir.OpMod:
		return token.REM
	case specir.OpEq:
		return token.EQL
	case specir.OpNeq:
		return token.NEQ
	case specir.OpLe:
		return token.LEQ
	case specir.OpGe:
		return token.GEQ
	case specir.OpLt:
		return token.LSS
	case specir.OpGt:
		return token.GTR
	case specir.OpAnd:
		return token.LAND
	case specir.OpOr:
		return token.LOR
	case specir.OpXor:
		return token.NEQ
	case specir.OpBitAnd:
		return token.AND
	case specir.OpBitOr:
		return token.OR
	case specir.OpBitXor:
		return token.XOR
	case specir.OpShl:
		return token.SHL
	case specir.OpShr:
		return token.SHR
	default:
		return token.EQL
	}
}

func convertCall(conv exprConverter, call *specir.ExprCall) ast.Expr {
	args := make([]ast.Expr, len(call.Args))
	for i, arg := range call.Args {
		args[i] = conv.Convert(arg)
	}
	return &ast.CallExpr{
		Fun:  &ast.Ident{Name: call.Name},
		Args: args,
	}
}

func convertConditional(conv exprConverter, cond *specir.ExprConditional) ast.Expr {
	resultType := conditionalResultType(cond.Then, cond.Else)
	return &ast.CallExpr{
		Fun: &ast.FuncLit{
			Type: &ast.FuncType{
				Params: &ast.FieldList{},
				Results: &ast.FieldList{
					List: []*ast.Field{
						{Type: resultType},
					},
				},
			},
			Body: &ast.BlockStmt{
				List: []ast.Stmt{
					&ast.IfStmt{
						Cond: conv.Convert(cond.Cond),
						Body: &ast.BlockStmt{
							List: []ast.Stmt{
								&ast.ReturnStmt{
									Results: []ast.Expr{conv.Convert(cond.Then)},
								},
							},
						},
						Else: &ast.BlockStmt{
							List: []ast.Stmt{
								&ast.ReturnStmt{
									Results: []ast.Expr{conv.Convert(cond.Else)},
								},
							},
						},
					},
				},
			},
		},
	}
}

func conditionalResultType(thenExpr, elseExpr specir.Expr) ast.Expr {
	thenType := inferredExprType(thenExpr)
	elseType := inferredExprType(elseExpr)
	if thenType != "" && thenType == elseType {
		return &ast.Ident{Name: thenType}
	}
	// An interface result keeps mixed or currently unknown branch types valid
	// for equality checks, while common scalar cases retain their concrete type.
	return &ast.InterfaceType{Methods: &ast.FieldList{}}
}

func inferredExprType(expr specir.Expr) string {
	switch e := expr.(type) {
	case *specir.ExprLiteral:
		switch e.Kind {
		case specir.LitBool:
			return "bool"
		case specir.LitInteger:
			return "int"
		case specir.LitReal, specir.LitFloat:
			return "float64"
		case specir.LitString:
			return "string"
		}
	case *specir.ExprUnary:
		if e.Op == specir.UnaryNot {
			return "bool"
		}
		return inferredExprType(e.Expr)
	case *specir.ExprBinary:
		switch e.Op {
		case specir.OpEq, specir.OpNeq, specir.OpLe, specir.OpGe, specir.OpLt, specir.OpGt,
			specir.OpAnd, specir.OpOr, specir.OpXor, specir.OpImplies:
			return "bool"
		default:
			left := inferredExprType(e.Left)
			if left == inferredExprType(e.Right) {
				return left
			}
		}
	case *specir.ExprConditional:
		thenType := inferredExprType(e.Then)
		if thenType == inferredExprType(e.Else) {
			return thenType
		}
	}
	return ""
}
