package whyml

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

// pexpr is a translated program expression. Its text is a closed WhyML
// expression (temporaries are bound inside it).
type pexpr struct {
	s string
	// call reports that the expression calls a Go function. Go evaluates
	// such calls in lexical left-to-right order, so they must not be
	// reordered relative to each other.
	call bool
}

// combine builds an expression from operands. WhyML does not fix the
// evaluation order of operands, so when an operand calls a Go function, the
// non-atomic operands are first let-bound from left to right: Go orders the
// calls that way, and reading the other operands left to right is one of the
// orders that Go allows for them. build receives the operand texts.
func (t *translator) combine(build func(ops []string) string, args ...pexpr) pexpr {
	anyCall := false
	for _, a := range args {
		anyCall = anyCall || a.call
	}
	strs := make([]string, len(args))
	nonAtomic := 0
	for i, a := range args {
		strs[i] = a.s
		if !isAtomic(a.s) {
			nonAtomic++
		}
	}
	if !anyCall || nonAtomic < 2 {
		return pexpr{s: build(strs), call: anyCall}
	}
	var lets []string
	for i, a := range args {
		if !isAtomic(a.s) {
			tmp := t.tmp("o")
			lets = append(lets, fmt.Sprintf("let %s = %s in", tmp, a.s))
			strs[i] = tmp
		}
	}
	return pexpr{s: "(" + strings.Join(lets, " ") + " " + build(strs) + ")", call: anyCall}
}

// apply builds the application `fn a1 ... an`, with an optional location
// attribute.
func (t *translator) apply(fn, loc string, args ...pexpr) pexpr {
	return t.combine(func(ops []string) string {
		app := fn
		if len(ops) > 0 {
			app += " " + strings.Join(ops, " ")
		}
		return "(" + withLoc(loc, app) + ")"
	}, args...)
}

// infix builds `l op r`, with an optional location attribute.
func (t *translator) infix(op, loc string, l, r pexpr) pexpr {
	return t.combine(func(ops []string) string {
		return "(" + withLoc(loc, ops[0]+" "+op+" "+ops[1]) + ")"
	}, l, r)
}

func withLoc(loc, e string) string {
	if loc == "" {
		return e
	}
	return loc + " " + e
}

// isAtomic reports whether a translated expression is a variable or a literal,
// whose evaluation cannot be affected by a call.
func isAtomic(s string) bool {
	if strings.HasPrefix(s, "(-") && strings.HasSuffix(s, ")") {
		s = s[2 : len(s)-1] // negative literal
	}
	return s != "" && !strings.ContainsAny(s, " ()[]")
}

func (t *translator) typeOf(e ast.Expr) types.Type {
	return t.info.Types[e].Type
}

func (t *translator) expr(e ast.Expr) pexpr {
	tv := t.info.Types[e]
	if tv.Value != nil {
		// Constant expressions are evaluated exactly at compile time.
		return pexpr{s: t.constant(tv, e)}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return t.expr(e.X)
	case *ast.Ident:
		if _, isNil := t.info.Uses[e].(*types.Nil); isNil {
			t.unsupported(e, "nil is not supported")
		}
		return pexpr{s: t.varOf(e).name}
	case *ast.BinaryExpr:
		return t.binary(e)
	case *ast.UnaryExpr:
		return t.unary(e)
	case *ast.IndexExpr:
		return t.index(e)
	case *ast.SliceExpr:
		return t.slice(e)
	case *ast.CallExpr:
		return t.callExpr(e)
	case *ast.CompositeLit:
		return t.compositeLit(e)
	default:
		t.unsupported(e, "expression %T is not supported", e)
	}
	return pexpr{}
}

func (t *translator) constant(tv types.TypeAndValue, at ast.Expr) string {
	if module := floatModule(tv.Type); module != "" {
		return t.floatLit(module, floatValue(module, tv.Value))
	}
	switch tv.Value.Kind() {
	case constant.Bool:
		if constant.BoolVal(tv.Value) {
			return "true"
		}
		return "false"
	case constant.Int:
		return intLit(tv.Value.ExactString())
	case constant.String:
		return t.stringLit(constant.StringVal(tv.Value))
	default:
		t.unsupported(at, "constant %s is not supported", tv.Value)
	}
	return ""
}

func (t *translator) requireInteger(e ast.Expr) {
	if !isInteger(t.typeOf(e)) {
		t.unsupported(e, "operands of type %s are not supported", t.typeOf(e))
	}
}

// arithOps maps Go arithmetic operators to WhyML (mach.int.Int): `/` and `%`
// are ComputerDivision (truncation, as in Go) and require a non-zero divisor.
var arithOps = map[token.Token]string{
	token.ADD: "+", token.SUB: "-", token.MUL: "*", token.QUO: "/", token.REM: "%",
}

var floatOps = map[string]string{"+": "add", "-": "sub", "*": "mul", "/": "div"}

func (t *translator) floatArithmetic(module, op string, left, right pexpr) pexpr {
	t.useFloat(module)
	return t.apply(module+"."+floatOps[op]+" "+module+".RNE", "", left, right)
}

func (t *translator) binary(e *ast.BinaryExpr) pexpr {
	switch e.Op {
	case token.ADD:
		if isString(t.typeOf(e)) {
			return t.apply("Bytes.(++)", "", t.expr(e.X), t.expr(e.Y))
		}
	case token.LAND, token.LOR:
		// Short-circuit evaluation, as in WhyML.
		l, r := t.expr(e.X), t.expr(e.Y)
		op := "&&"
		if e.Op == token.LOR {
			op = "||"
		}
		return pexpr{s: "(" + l.s + " " + op + " " + r.s + ")", call: l.call || r.call}
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return t.comparison(e.Op, e.X, e.Y, e)
	case token.SHL, token.SHR, token.AND, token.OR, token.XOR, token.AND_NOT:
		t.unsupported(e, "operator %s is not supported yet (integers are unbounded)", e.Op)
	}
	return t.arithOp(e.Op, e, t.expr(e.X), t.expr(e.Y), e)
}

// arithOp applies a Go arithmetic operator to translated operands.
func (t *translator) arithOp(op token.Token, operand ast.Expr, x, y pexpr, at ast.Node) pexpr {
	if module := floatModule(t.typeOf(operand)); module != "" {
		return t.floatArithmetic(module, op.String(), x, y)
	}
	t.requireInteger(operand)
	why, ok := arithOps[op]
	if !ok {
		t.unsupported(at, "operator %s is not supported", op)
	}
	loc := ""
	if op == token.QUO || op == token.REM {
		loc = t.loc(at) // division by zero
	}
	return t.infix(why, loc, x, y)
}

func (t *translator) floatComparison(module, op string, left, right pexpr) pexpr {
	t.useFloat(module)
	funcs := map[string]string{
		"==": "eq", "!=": "eq", "<": "lt", "<=": "le", ">": "gt", ">=": "ge",
	}
	result := t.apply(module+"."+funcs[op], "", left, right)
	if op == "!=" {
		result.s = "(not " + result.s + ")"
	}
	return result
}

func (t *translator) comparison(op token.Token, x, y ast.Expr, at ast.Node) pexpr {
	xt := t.typeOf(x)
	l, r := t.expr(x), t.expr(y)
	if module := floatModule(xt); module != "" {
		return t.floatComparison(module, op.String(), l, r)
	}
	if isBool(xt) {
		var s string
		switch op {
		case token.EQL:
			s = fmt.Sprintf("(if %s then %s else not %s)", l.s, r.s, r.s)
		case token.NEQ:
			s = fmt.Sprintf("(if %s then not %s else %s)", l.s, r.s, r.s)
		default:
			t.unsupported(at, "operator %s on booleans", op)
		}
		// l is evaluated before r in both branches: Go order.
		return pexpr{s: s, call: l.call || r.call}
	}
	if isString(xt) && (op == token.EQL || op == token.NEQ) {
		equal := t.apply("go_string_equal", "", l, r)
		if op == token.NEQ {
			equal.s = "(not " + equal.s + ")"
		}
		return equal
	}
	if !isInteger(xt) {
		t.unsupported(at, "comparison of %s values is not supported", xt)
	}
	if op == token.NEQ {
		eq := t.infix("=", "", l, r)
		return pexpr{s: "(not " + eq.s + ")", call: eq.call}
	}
	ops := map[token.Token]string{token.EQL: "=", token.LSS: "<", token.LEQ: "<=", token.GTR: ">", token.GEQ: ">="}
	return t.infix(ops[op], "", l, r)
}

func (t *translator) unary(e *ast.UnaryExpr) pexpr {
	switch e.Op {
	case token.NOT:
		x := t.expr(e.X)
		return pexpr{s: "(not " + x.s + ")", call: x.call}
	case token.ADD:
		return t.expr(e.X)
	case token.SUB:
		if module := floatModule(t.typeOf(e.X)); module != "" {
			return t.apply(module+".neg", "", t.expr(e.X))
		}
		t.requireInteger(e)
		x := t.expr(e.X)
		return pexpr{s: "(- " + x.s + ")", call: x.call}
	default:
		t.unsupported(e, "unary operator %s is not supported", e.Op)
	}
	return pexpr{}
}

func (t *translator) index(e *ast.IndexExpr) pexpr {
	if isString(t.typeOf(e.X)) {
		return t.apply("go_byte_at", t.loc(e), t.expr(e.X), t.expr(e.Index))
	}
	if _, ok := sliceElem(t.typeOf(e.X)); !ok {
		t.unsupported(e, "indexing values of type %s is not supported", t.typeOf(e.X))
	}
	t.requireInteger(e.Index)
	loc := t.loc(e)
	return t.combine(func(ops []string) string {
		return "(" + withLoc(loc, ops[0]+"["+ops[1]+"]") + ")"
	}, t.expr(e.X), t.expr(e.Index))
}

func (t *translator) slice(e *ast.SliceExpr) pexpr {
	if !isString(t.typeOf(e.X)) || e.Slice3 {
		t.unsupported(e, "slicing is only supported for strings")
	}
	base := t.expr(e.X)
	var low, high pexpr
	if e.Low != nil {
		low = t.expr(e.Low)
	}
	if e.High != nil {
		high = t.expr(e.High)
	}
	return t.substring(t.loc(e), base, low, high)
}

func (t *translator) substring(loc string, base, low, high pexpr) pexpr {
	if high.s == "" {
		if low.s == "" {
			return base
		}
		return t.apply("Bytes.([_..])", loc, base, low)
	}
	if low.s == "" {
		low.s = "0"
	}
	return t.apply("Bytes.([..])", loc, base, low, high)
}

func (t *translator) callExpr(e *ast.CallExpr) pexpr {
	if tv := t.info.Types[e.Fun]; tv.IsType() {
		return t.conversion(e)
	}
	if id, ok := ast.Unparen(e.Fun).(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok {
			return t.builtin(b.Name(), e)
		}
	}
	callee := t.calledFunc(e)
	if callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == "math" {
		switch callee.Name() {
		case "NaN":
			zero := pexpr{s: t.floatLit("F64", 0)}
			return t.floatArithmetic("F64", "/", zero, zero)
		case "IsNaN":
			t.usesFloat64 = true
			return t.apply("F64.is_nan", "", t.expr(e.Args[0]))
		case "Inf", "IsInf":
			t.usesFloat64, t.usesInfinity = true, true
			if callee.Name() == "Inf" {
				return t.apply("go_inf", "", t.expr(e.Args[0]))
			}
			return t.apply("go_is_inf", "", t.expr(e.Args[0]), t.expr(e.Args[1]))
		}
	}
	if t.concurrent[callee] || t.workers[callee] != nil {
		t.unsupported(e, "ordinary calls to concurrent entries or workers are unsupported")
	}
	name, ok := t.funcNames[callee]
	if !ok {
		t.unsupported(e, "call of %s is not supported", types.ExprString(e.Fun))
	}
	if len(e.Args) == 1 {
		if tup, ok := t.typeOf(e.Args[0]).(*types.Tuple); ok && tup.Len() > 1 {
			t.unsupported(e, "passing multiple results as arguments is not supported")
		}
	}
	var args []pexpr
	for _, a := range e.Args {
		args = append(args, t.expr(a))
	}
	if len(args) == 0 {
		args = []pexpr{{s: "()"}}
	}
	res := t.apply(name, t.loc(e), args...)
	res.call = true
	return res
}

// conversion translates T(x). Integers are unbounded, so conversions between
// integer types are the identity (truncation is not modelled yet).
func (t *translator) conversion(e *ast.CallExpr) pexpr {
	if len(e.Args) != 1 {
		t.unsupported(e, "malformed conversion")
	}
	to, from := t.typeOf(e), t.typeOf(e.Args[0])
	if dst, src := floatModule(to), floatModule(from); dst != "" && src != "" {
		return t.convertFloat(dst, src, t.expr(e.Args[0]))
	}
	if isBool(to) && isBool(from) ||
		isInteger(to) && isInteger(from) ||
		isString(to) && isString(from) {
		return t.expr(e.Args[0])
	}
	t.unsupported(e, "conversion from %s to %s is not supported", from, to)
	return pexpr{}
}

func (t *translator) builtin(name string, e *ast.CallExpr) pexpr {
	switch name {
	case "len":
		typ := t.typeOf(e.Args[0])
		fn := lengthFunc(typ)
		if fn == "" {
			t.unsupported(e, "len of %s is not supported", typ)
		}
		return t.apply(fn, "", t.expr(e.Args[0]))
	case "make":
		elem, ok := sliceElem(t.typeOf(e))
		if !ok || len(e.Args) < 2 {
			t.unsupported(e, "make is only supported for slices with a length")
		}
		if len(e.Args) > 2 {
			t.warn(e, "slice capacity is not modelled")
		}
		zero := pexpr{s: t.zeroValue(elem, e)}
		return t.apply("Array.make", t.loc(e), t.expr(e.Args[1]), zero)
	default:
		t.unsupported(e, "built-in function %s is not supported", name)
	}
	return pexpr{}
}

// compositeLit translates a slice literal []T{e1, ..., en}.
func (t *translator) compositeLit(e *ast.CompositeLit) pexpr {
	elem, ok := sliceElem(t.typeOf(e))
	if !ok {
		t.unsupported(e, "composite literals of type %s are not supported", t.typeOf(e))
	}
	s := t.tmp("lit")
	parts := []string{fmt.Sprintf("let %s = Array.make %d %s in", s, len(e.Elts), t.zeroValue(elem, e))}
	call := false
	for i, el := range e.Elts {
		if _, keyed := el.(*ast.KeyValueExpr); keyed {
			t.unsupported(el, "keyed slice literals are not supported")
		}
		v := t.expr(el)
		call = call || v.call
		parts = append(parts, fmt.Sprintf("%s[%d] <- %s;", s, i, v.s))
	}
	return pexpr{s: "(" + strings.Join(parts, " ") + " " + s + ")", call: call}
}

// checkOrder warns about expressions whose result depends on the evaluation
// order that Go leaves unspecified: the order of variable reads relative to
// function calls. Here: a slice element read next to a call that receives the
// same slice (and may modify it), e.g. `a[0] + f(a)`.
func (t *translator) checkOrder(exprs ...ast.Expr) {
	passed := map[types.Object]ast.Node{}
	var callArgs []ast.Node
	for _, root := range exprs {
		ast.Inspect(root, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || t.calledFunc(call) == nil {
				return true
			}
			for _, a := range call.Args {
				if id, ok := ast.Unparen(a).(*ast.Ident); ok {
					if _, isSlice := sliceElem(t.typeOf(id)); isSlice {
						passed[t.info.Uses[id]] = call
					}
				}
				callArgs = append(callArgs, a)
			}
			return true
		})
	}
	if len(passed) == 0 {
		return
	}
	inCallArgs := func(n ast.Node) bool {
		for _, a := range callArgs {
			if a.Pos() <= n.Pos() && n.End() <= a.End() {
				return true
			}
		}
		return false
	}
	for _, root := range exprs {
		ast.Inspect(root, func(n ast.Node) bool {
			ix, ok := n.(*ast.IndexExpr)
			if !ok {
				return true
			}
			id, ok := ast.Unparen(ix.X).(*ast.Ident)
			if !ok {
				return true
			}
			if call, ok := passed[t.info.Uses[id]]; ok && !inCallArgs(ix) {
				t.warn(ix, "Go does not specify whether %s is read before or after the call at %s, which may modify it; the translation evaluates operands left to right",
					types.ExprString(ix), t.fset.Position(call.Pos()))
			}
			return true
		})
	}
}
