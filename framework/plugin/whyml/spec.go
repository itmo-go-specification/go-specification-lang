package whyml

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"sort"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// Specification terms are mathematical: integers are unbounded (int), as in
// ACSL. Go integer values are translated to int as well.

type specCtx struct {
	scope    *scope
	bound    *boundScope
	results  []string     // names of \result, \result_1, ...
	resTypes []types.Type // their Go types
	post     bool         // \result and \old are allowed
	loop     bool         // \old (function entry) is allowed
	inOld    bool         // inside \old(...)
}

type boundScope struct {
	parent *boundScope
	name   string // GOSL name
	why    string // WhyML name
	typ    specir.TypeExpr
}

func (b *boundScope) lookup(name string) *boundScope {
	for ; b != nil; b = b.parent {
		if b.name == name {
			return b
		}
	}
	return nil
}

type skind int

const (
	sInt  skind = iota // mathematical integer
	sBool              // bool term
	sProp              // formula
	sGo                // value of a Go type (see goTyp)
)

type sval struct {
	s      string
	kind   skind
	goTyp  types.Type
	number constant.Value
}

func (v sval) floatModule() string {
	if v.kind == sGo {
		return floatModule(v.goTyp)
	}
	return ""
}

func floatOperands(left, right sval) string {
	if module := left.floatModule(); module != "" && left.number == nil {
		return module
	}
	if module := right.floatModule(); module != "" {
		return module
	}
	return left.floatModule()
}

func (t *translator) asFloat(module string, v sval, e specir.Expr) string {
	if v.number != nil {
		value := floatValue(module, v.number)
		if math.IsInf(value, 0) {
			t.specErr(e, "constant overflows %s", module)
		}
		return t.floatLit(module, value)
	}
	if v.floatModule() == module {
		return v.s
	}
	t.specErr(e, "expected a %s operand or an explicit conversion", module)
	return ""
}

func (t *translator) specErr(e specir.Expr, format string, args ...interface{}) {
	off := -1
	if e != nil {
		off = e.GetSpan().Start
	}
	t.specErrAt(off, format, args...)
}

func (t *translator) specErrAt(off int, format string, args ...interface{}) {
	pos := token.NoPos
	if f := t.fset.File(t.astData.File.Pos()); f != nil && off >= 0 && off <= f.Size() {
		pos = f.Pos(off)
	}
	panic(unsupportedError{pos: pos, msg: "annotation: " + fmt.Sprintf(format, args...)})
}

// isNumeric reports whether a value can be used as a mathematical integer.
func (t *translator) isNumeric(v sval) bool {
	if v.kind == sInt {
		return true
	}
	return v.kind == sGo && isInteger(v.goTyp)
}

func (t *translator) isBoolean(v sval) bool {
	return v.kind == sBool || v.kind == sProp || v.kind == sGo && isBool(v.goTyp)
}

func (t *translator) isString(v sval) bool {
	return v.kind == sGo && isString(v.goTyp)
}

// asInt is an integer term.
func (t *translator) asInt(v sval, e specir.Expr) string {
	if !t.isNumeric(v) {
		t.specErr(e, "integer expected in %s", specir.Format(e))
	}
	return v.s
}

func (t *translator) asProp(v sval, e specir.Expr) string {
	switch {
	case v.kind == sProp:
		return v.s
	case v.s == "True":
		return "true"
	case v.s == "False":
		return "false"
	case t.isBoolean(v):
		return "(" + v.s + " = True)"
	}
	t.specErr(e, "predicate expected in %s", specir.Format(e))
	return ""
}

func (t *translator) asBoolTerm(v sval) string {
	if v.kind == sProp {
		return "(if " + v.s + " then True else False)"
	}
	return v.s
}

// pred translates a predicate to a WhyML formula.
func (t *translator) pred(e specir.Expr, c *specCtx) string {
	return t.asProp(t.term(e, c), e)
}

// term translates an expression; formulas are returned as sProp.
func (t *translator) term(e specir.Expr, c *specCtx) sval {
	switch e := e.(type) {
	case *specir.ExprLiteral:
		switch e.Kind {
		case specir.LitString:
			return sval{s: t.stringLit(e.Str), kind: sGo, goTyp: types.Typ[types.String]}
		case specir.LitBool:
			if e.Bool {
				return sval{s: "True", kind: sBool}
			}
			return sval{s: "False", kind: sBool}
		case specir.LitInteger:
			return sval{s: intLit(fmt.Sprint(e.Int)), kind: sInt, number: constant.MakeInt64(e.Int)}
		case specir.LitFloat:
			return sval{number: constant.MakeFloat64(e.Float), kind: sGo, goTyp: types.Typ[types.UntypedFloat]}
		case specir.LitReal:
			return sval{number: constant.MakeFloat64(e.Real), kind: sGo, goTyp: types.Typ[types.UntypedFloat]}
		default:
			t.specErr(e, "only integer, floating-point, boolean and string literals are supported")
		}
	case *specir.ExprVar:
		return t.specVar(e, c)
	case *specir.ExprResult:
		if !c.post {
			t.specErr(e, `\result is only allowed in ensures clauses`)
		}
		if e.Index >= len(c.results) {
			t.specErr(e, `\result_%d does not exist`, e.Index)
		}
		return sval{s: c.results[e.Index], kind: sGo, goTyp: c.resTypes[e.Index]}
	case *specir.ExprOld:
		if !c.post && !c.loop {
			t.specErr(e, `\old is only allowed in ensures clauses and loop invariants`)
		}
		inner := *c
		inner.inOld = true
		v := t.term(e.Inner, &inner)
		v.s = "(old " + v.s + ")"
		return v
	case *specir.ExprIndex:
		base := t.term(e.Base, c)
		idx := t.asInt(t.term(e.Index, c), e.Index)
		if t.isString(base) {
			return sval{s: "(go_byte_at " + base.s + " " + idx + ")", kind: sInt}
		}
		if base.kind != sGo {
			t.specErr(e, "indexing requires a string or slice")
		}
		elem, ok := sliceElem(base.goTyp)
		if !ok {
			t.specErr(e, "indexing requires a string or slice in %s", specir.Format(e))
		}
		return sval{s: base.s + "[" + idx + "]", kind: sGo, goTyp: elem}
	case *specir.ExprSlice:
		return t.specSlice(e, c)
	case *specir.ExprUnary:
		switch e.Op {
		case specir.UnaryNot:
			return sval{s: "(not " + t.pred(e.Expr, c) + ")", kind: sProp}
		case specir.UnaryMinus:
			value := t.term(e.Expr, c)
			if value.number != nil {
				value.number = constant.UnaryOp(token.SUB, value.number, 0)
			}
			if module := value.floatModule(); module != "" {
				if value.number == nil {
					value.s = "(" + module + ".neg " + value.s + ")"
				}
				return value
			}
			return sval{s: "(- " + t.asInt(value, e.Expr) + ")", kind: sInt, number: value.number}
		default:
			return t.term(e.Expr, c)
		}
	case *specir.ExprBinary:
		return t.specBinary(e, c)
	case *specir.ExprConditional:
		cond := t.pred(e.Cond, c)
		a, b := t.term(e.Then, c), t.term(e.Else, c)
		switch {
		case t.isNumeric(a) && t.isNumeric(b):
			return sval{s: fmt.Sprintf("(if %s then %s else %s)", cond, t.asInt(a, e.Then), t.asInt(b, e.Else)), kind: sInt}
		case t.isBoolean(a) && t.isBoolean(b):
			return sval{s: fmt.Sprintf("(if %s then %s else %s)", cond, t.asProp(a, e.Then), t.asProp(b, e.Else)), kind: sProp}
		default:
			t.specErr(e, "branches of %s have different types", specir.Format(e))
		}
	case *specir.ExprCall:
		return t.specCall(e, c)
	case *specir.ExprQuantifier:
		return sval{s: t.quantifier(e, c), kind: sProp}
	default:
		t.specErr(e, "unsupported annotation expression %T", e)
	}
	return sval{}
}

func (t *translator) specVar(e *specir.ExprVar, c *specCtx) sval {
	if b := c.bound.lookup(e.Name); b != nil {
		switch b.typ.Kind {
		case specir.TypeInteger:
			return sval{s: b.why, kind: sInt}
		case specir.TypeBoolean:
			return sval{s: b.why, kind: sBool}
		}
	}
	if v := c.scope.lookup(e.Name); v != nil {
		name := v.name
		if c.inOld {
			switch {
			case v.entry != "":
				name = v.entry // value passed by the caller
			case v.mutable:
				t.specErr(e, `\old(%s): local variables have no value at function entry`, e.Name)
			}
		}
		return sval{s: name, kind: sGo, goTyp: v.typ}
	}
	if cnst := t.lookupConst(e.Name); cnst != nil {
		if isString(cnst.Type()) {
			return sval{s: t.stringLit(constant.StringVal(cnst.Val())), kind: sGo, goTyp: cnst.Type()}
		}
		if module := floatModule(cnst.Type()); module != "" {
			if cnst.Type() == types.Typ[types.UntypedFloat] {
				return sval{number: cnst.Val(), kind: sGo, goTyp: cnst.Type()}
			}
			return sval{s: t.floatLit(module, floatValue(module, cnst.Val())), kind: sGo, goTyp: cnst.Type()}
		}
		return sval{s: "(" + cnst.Val().ExactString() + ")", kind: sInt, number: cnst.Val()}
	}
	t.specErr(e, "unknown identifier %q (an expression the annotation parser did not understand is also reported this way)", e.Name)
	return sval{}
}

func (t *translator) lookupConst(name string) *types.Const {
	for id, obj := range t.info.Defs {
		if c, ok := obj.(*types.Const); ok && id.Name == name && c.Parent() == c.Pkg().Scope() {
			if isInteger(c.Type()) || isString(c.Type()) || floatModule(c.Type()) != "" {
				return c
			}
		}
	}
	return nil
}

func (t *translator) specSlice(e *specir.ExprSlice, c *specCtx) sval {
	base := t.term(e.Base, c)
	if !t.isString(base) {
		t.specErr(e, "slicing requires a string")
	}
	var low, high pexpr
	if e.Low != nil {
		low.s = t.asInt(t.term(e.Low, c), e.Low)
	}
	if e.High != nil {
		high.s = t.asInt(t.term(e.High, c), e.High)
	}
	base.s = t.substring("", pexpr{s: base.s}, low, high).s
	return base
}

func (t *translator) specBinary(e *specir.ExprBinary, c *specCtx) sval {
	switch e.Op {
	case specir.OpAnd, specir.OpOr, specir.OpImplies, specir.OpXor:
		l, r := t.pred(e.Left, c), t.pred(e.Right, c)
		switch e.Op {
		case specir.OpAnd:
			return sval{s: "(" + l + " /\\ " + r + ")", kind: sProp}
		case specir.OpOr:
			return sval{s: "(" + l + " \\/ " + r + ")", kind: sProp}
		case specir.OpImplies:
			return sval{s: "(" + l + " -> " + r + ")", kind: sProp}
		default:
			return sval{s: "(not (" + l + " <-> " + r + "))", kind: sProp}
		}
	case specir.OpEq, specir.OpNeq, specir.OpLt, specir.OpLe, specir.OpGt, specir.OpGe:
		l, r := t.term(e.Left, c), t.term(e.Right, c)
		if module := floatOperands(l, r); module != "" {
			left := pexpr{s: t.asFloat(module, l, e.Left)}
			right := pexpr{s: t.asFloat(module, r, e.Right)}
			return sval{s: t.floatComparison(module, e.Op.String(), left, right).s, kind: sProp}
		}
		if e.Op != specir.OpEq && e.Op != specir.OpNeq {
			ls, rs := t.asInt(l, e.Left), t.asInt(r, e.Right)
			return sval{s: "(" + ls + " " + e.Op.String() + " " + rs + ")", kind: sProp}
		}
		eq, neq := "=", "<>"
		var ls, rs string
		switch {
		case t.isNumeric(l) && t.isNumeric(r):
			ls, rs = t.asInt(l, e.Left), t.asInt(r, e.Right)
		case t.isBoolean(l) && t.isBoolean(r):
			ls, rs = t.asProp(l, e.Left), t.asProp(r, e.Right)
			p := "(" + ls + " <-> " + rs + ")"
			if e.Op == specir.OpNeq {
				p = "(not " + p + ")"
			}
			return sval{s: p, kind: sProp}
		case t.isString(l) && t.isString(r),
			l.kind == sGo && r.kind == sGo && types.Identical(l.goTyp, r.goTyp):
			ls, rs = l.s, r.s
		default:
			t.specErr(e, "cannot compare the operands of %s", specir.Format(e))
		}
		op := eq
		if e.Op == specir.OpNeq {
			op = neq
		}
		return sval{s: "(" + ls + " " + op + " " + rs + ")", kind: sProp}
	case specir.OpAdd, specir.OpSub, specir.OpMul, specir.OpDiv, specir.OpMod:
		left, right := t.term(e.Left, c), t.term(e.Right, c)
		if module := floatOperands(left, right); module != "" {
			if _, ok := floatOps[e.Op.String()]; !ok {
				t.specErr(e, "operator %s is not supported for floating-point values", e.Op)
			}
			l := pexpr{s: t.asFloat(module, left, e.Left)}
			r := pexpr{s: t.asFloat(module, right, e.Right)}
			return floatTerm(module, t.floatArithmetic(module, e.Op.String(), l, r).s)
		}
		if e.Op == specir.OpAdd && t.isString(left) && t.isString(right) {
			return sval{s: "(Bytes.(++) " + left.s + " " + right.s + ")", kind: sGo, goTyp: left.goTyp}
		}
		l := t.asInt(left, e.Left)
		r := t.asInt(right, e.Right)
		// ACSL integer division truncates towards zero, like C and Go.
		switch e.Op {
		case specir.OpDiv:
			return sval{s: "(div " + l + " " + r + ")", kind: sInt}
		case specir.OpMod:
			return sval{s: "(mod " + l + " " + r + ")", kind: sInt}
		}
		return sval{s: "(" + l + " " + e.Op.String() + " " + r + ")", kind: sInt}
	}
	t.specErr(e, "operator %s is not supported in annotations", e.Op)
	return sval{}
}

// specBuiltins are predicates over slices provided by Why3's array library.
var specBuiltins = map[string]struct {
	why   string
	arity int
}{
	// permutation(a, b): b is a permutation of a (same length and elements)
	"permutation": {"permut_all", 2},
	// permutation_range(a, b, l, u): permutation of a[l..u) with the rest unchanged
	"permutation_range": {"permut_sub", 4},
	// exchange(a, b, i, j): b is a with a[i] and a[j] swapped
	"exchange": {"exchange", 4},
}

func floatTerm(module, text string) sval {
	kind := types.Float64
	if module == "F32" {
		kind = types.Float32
	}
	return sval{s: text, kind: sGo, goTyp: types.Typ[kind]}
}

func (t *translator) specCall(e *specir.ExprCall, c *specCtx) sval {
	if (e.Name == "float32" || e.Name == "float64") && len(e.Args) == 1 {
		module := "F64"
		if e.Name == "float32" {
			module = "F32"
		}
		arg := t.term(e.Args[0], c)
		if src := arg.floatModule(); src != "" && arg.number == nil {
			return floatTerm(module, t.convertFloat(module, src, pexpr{s: arg.s}).s)
		}
		return floatTerm(module, t.asFloat(module, arg, e.Args[0]))
	}
	if e.Name == "len" && len(e.Args) == 1 {
		a := t.term(e.Args[0], c)
		if a.kind == sGo {
			if fn := lengthFunc(a.goTyp); fn != "" {
				return sval{s: "(" + fn + " " + a.s + ")", kind: sInt}
			}
		}
		t.specErr(e, "len expects a slice or string")
	}
	args := make([]string, len(e.Args))
	argVals := make([]sval, len(e.Args))
	for i, a := range e.Args {
		argVals[i] = t.term(a, c)
	}
	if b, ok := specBuiltins[e.Name]; ok {
		if len(e.Args) != b.arity {
			t.specErr(e, "%s expects %d arguments", e.Name, b.arity)
		}
		for i, v := range argVals {
			if _, isSlice := sliceElem(v.goTyp); v.kind == sGo && isSlice {
				args[i] = v.s
			} else {
				args[i] = t.asInt(v, e.Args[i])
			}
		}
		return sval{s: "(" + b.why + " " + strings.Join(args, " ") + ")", kind: sProp}
	}
	decl, ok := t.astData.Spec.LogicDecls[e.Name]
	if !ok || decl.Kind == specir.LogicLemma {
		t.specErr(e, "unknown function or predicate %s", e.Name)
	}
	if len(decl.Params) != len(e.Args) {
		t.specErr(e, "%s expects %d arguments", e.Name, len(decl.Params))
	}
	for i, v := range argVals {
		switch decl.Params[i].Type.Kind {
		case specir.TypeInteger:
			args[i] = t.asInt(v, e.Args[i])
		case specir.TypeBoolean:
			args[i] = t.asBoolTerm(v)
		}
	}
	app := "(" + t.logicNames[e.Name] + " " + strings.Join(args, " ") + ")"
	switch {
	case decl.Kind == specir.LogicPredicate:
		return sval{s: app, kind: sProp}
	case decl.ResultType.Kind == specir.TypeBoolean:
		return sval{s: app, kind: sBool}
	default:
		return sval{s: app, kind: sInt}
	}
}

func (t *translator) quantifier(e *specir.ExprQuantifier, c *specCtx) string {
	inner := *c
	var binders []string
	for _, v := range e.Vars {
		ty := logicType(v.Type)
		if ty == "" {
			t.specErr(e, "quantification over %s is not supported", v.Type)
		}
		why := lident(v.Name)
		inner.bound = &boundScope{parent: inner.bound, name: v.Name, why: why, typ: v.Type}
		binders = append(binders, why+": "+ty)
	}
	q := "forall"
	if e.Kind == specir.QuantifierExists {
		q = "exists"
	}
	return fmt.Sprintf("(%s %s. %s)", q, strings.Join(binders, ", "), t.pred(e.Body, &inner))
}

func logicType(te specir.TypeExpr) string {
	switch te.Kind {
	case specir.TypeInteger:
		return "int"
	case specir.TypeBoolean:
		return "bool"
	}
	return ""
}

// logicDecls translates GOSL logic functions, predicates and lemmas.
func (t *translator) logicDecls() []string {
	if t.astData.Spec == nil {
		return nil
	}
	var names []string
	for name := range t.astData.Spec.LogicDecls {
		names = append(names, name)
	}
	// declarations in source order
	decls := t.astData.Spec.LogicDecls
	sort.Slice(names, func(i, j int) bool { return decls[names[i]].Span.Start < decls[names[j]].Span.Start })
	for _, n := range names {
		t.logicNames[n] = t.freshGlobal(lident(n))
	}

	var out []string
	for _, n := range names {
		d := decls[n]
		text, err := t.logicDecl(d)
		if err != nil {
			t.diags = append(t.diags, Diagnostic{Pos: t.specPos(d.Span), Message: err.Error()})
			continue
		}
		out = append(out, text)
	}
	return out
}

func (t *translator) specPos(sp specir.Span) token.Position {
	f := t.fset.File(t.astData.File.Pos())
	if f == nil || sp.Start < 0 || sp.Start > f.Size() {
		return token.Position{}
	}
	return t.fset.Position(f.Pos(sp.Start))
}

func (t *translator) logicDecl(d *specir.LogicDecl) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(unsupportedError)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("%s (logic declaration %s not translated)", u.msg, d.Name)
		}
	}()
	c := &specCtx{scope: &scope{names: map[string]*varInfo{}}}
	var params []string
	for _, p := range d.Params {
		ty := logicType(p.Type)
		if ty == "" {
			return "", fmt.Errorf("parameter %s of %s: type %s is not supported (only integer and boolean)", p.Name, d.Name, p.Type)
		}
		why := lident(p.Name)
		c.bound = &boundScope{parent: c.bound, name: p.Name, why: why, typ: p.Type}
		params = append(params, fmt.Sprintf("(%s: %s)", why, ty))
	}
	name := t.logicNames[d.Name]
	loc := t.specLoc(d.Span)
	switch d.Kind {
	case specir.LogicPredicate:
		return fmt.Sprintf("predicate %s %s =\n  %s\n", name, strings.Join(params, " "), t.pred(d.Body, c)), nil
	case specir.LogicFunction:
		ty := logicType(d.ResultType)
		if ty == "" {
			return "", fmt.Errorf("result type %s of %s is not supported", d.ResultType, d.Name)
		}
		v := t.term(d.Body, c)
		body := ""
		if ty == "bool" {
			body = t.asBoolTerm(v)
		} else {
			body = t.asInt(v, d.Body)
		}
		return fmt.Sprintf("function %s %s : %s =\n  %s\n", name, strings.Join(params, " "), ty, body), nil
	case specir.LogicLemma:
		kw := "lemma"
		if d.ClauseKind == specir.ClauseAdmit {
			kw = "axiom"
		}
		return fmt.Sprintf("%s %s: %s [@expl:lemma %s] %s\n", kw, name, loc, d.Name, t.pred(d.Body, c)), nil
	}
	return "", fmt.Errorf("unsupported logic declaration %s", d.Name)
}
