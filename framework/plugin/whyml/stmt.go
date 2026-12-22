package whyml

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// Statements are translated to lists of WhyML lines. A line either ends
// with ";" (a unit expression in a sequence) or with "in" (a let binding that
// scopes over the following lines). Sequences are closed by "()".

func indent(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "  " + l
	}
	return out
}

// beginEnd wraps lines in a `begin ... end;` block, closing the sequence.
func beginEnd(lines []string) []string {
	out := []string{"begin"}
	out = append(out, indent(append(lines, "()"))...)
	return append(out, "end;")
}

// block translates a statement list in a new scope. Assertions located
// between the statements, from `from` to `to`, are inserted at their place.
func (t *translator) block(stmts []ast.Stmt, from, to token.Pos) []string {
	t.pushScope()
	defer t.popScope()
	var out []string
	prev := from
	for _, s := range stmts {
		out = append(out, t.assertsBetween(prev, s.Pos())...)
		out = append(out, t.stmt(s)...)
		prev = s.End()
	}
	return append(out, t.assertsBetween(prev, to)...)
}

func (t *translator) blockBody(b *ast.BlockStmt) []string {
	return t.withStatementContracts(b, func() []string {
		return t.block(b.List, b.Lbrace, b.Rbrace)
	})
}

func (t *translator) assertsBetween(from, to token.Pos) []string {
	if t.astData.Spec == nil {
		return nil
	}
	lo, hi := t.fset.Position(from).Offset, t.fset.Position(to).Offset
	var out []string
	for _, a := range t.astData.Spec.Asserts {
		if a.Span.Start >= lo && a.Span.End <= hi {
			out = append(out, "assert { "+t.clause("assertion", a.Assertion, &specCtx{scope: t.fn.scope})+" };")
		}
	}
	return out
}

func (t *translator) stmt(s ast.Stmt) []string {
	return t.withStatementContracts(s, func() []string { return t.stmtCore(s) })
}

func (t *translator) stmtCore(s ast.Stmt) []string {
	switch s := s.(type) {
	case *ast.EmptyStmt:
		return nil
	case *ast.DeclStmt:
		return t.declStmt(s)
	case *ast.AssignStmt:
		switch s.Tok {
		case token.DEFINE:
			return t.define(s.Lhs, s.Rhs)
		case token.ASSIGN:
			return t.assign(s)
		default:
			return t.opAssign(s)
		}
	case *ast.IncDecStmt:
		op := token.ADD
		if s.Tok == token.DEC {
			op = token.SUB
		}
		t.requireInteger(s.X)
		return t.update(s.X, func(old pexpr) pexpr {
			return t.arithOp(op, old, pexpr{s: "1"}, s)
		})
	case *ast.ExprStmt:
		return t.exprStmt(s)
	case *ast.ReturnStmt:
		return t.returnStmt(s)
	case *ast.BlockStmt:
		return beginEnd(t.block(s.List, s.Lbrace, s.Rbrace))
	case *ast.IfStmt:
		return t.ifStmt(s)
	case *ast.ForStmt:
		return t.forStmt(s, "")
	case *ast.RangeStmt:
		return t.rangeStmt(s, "")
	case *ast.SwitchStmt:
		return t.switchStmt(s, "")
	case *ast.LabeledStmt:
		switch inner := s.Stmt.(type) {
		case *ast.ForStmt:
			return t.withStatementContracts(inner, func() []string { return t.forStmt(inner, s.Label.Name) })
		case *ast.RangeStmt:
			return t.withStatementContracts(inner, func() []string { return t.rangeStmt(inner, s.Label.Name) })
		case *ast.SwitchStmt:
			return t.withStatementContracts(inner, func() []string { return t.switchStmt(inner, s.Label.Name) })
		default:
			t.unsupported(s, "labels are only supported on loops and switch statements")
		}
	case *ast.BranchStmt:
		return t.branch(s)
	default:
		t.unsupported(s, "statement %T is not supported", s)
	}
	return nil
}

// ---------------------------------------------------------------------------
// declarations and assignments

func (t *translator) declStmt(s *ast.DeclStmt) []string {
	gd := s.Decl.(*ast.GenDecl)
	switch gd.Tok {
	case token.CONST, token.TYPE:
		return nil // constants are folded by the type checker
	case token.VAR:
		var out []string
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			if len(vs.Values) == 0 {
				for _, id := range vs.Names {
					obj := t.info.Defs[id]
					zero := t.zeroValue(obj.Type(), id)
					out = append(out, t.bindNew(id, obj, zero))
				}
				continue
			}
			lhs := make([]ast.Expr, len(vs.Names))
			for i, id := range vs.Names {
				lhs[i] = id
			}
			out = append(out, t.define(lhs, vs.Values)...)
		}
		return out
	}
	t.unsupported(s, "declaration %s is not supported", gd.Tok)
	return nil
}

// bindNew declares a new Go variable bound to an already translated value.
func (t *translator) bindNew(id *ast.Ident, obj types.Object, value string) string {
	if id.Name == "_" {
		return fmt.Sprintf("let _ = %s in", value)
	}
	v := t.declare(id, obj)
	if v.mutable {
		return fmt.Sprintf("let ref %s = %s in", v.name, value)
	}
	return fmt.Sprintf("let %s = %s in", v.name, value)
}

// define translates `x, y := e1, e2` (and `var x, y = e1, e2`): all right-hand
// sides are evaluated before any variable is bound.
func (t *translator) define(lhs []ast.Expr, rhs []ast.Expr) []string {
	t.checkOrder(rhs...)
	var out []string
	var values []string
	if len(rhs) == 1 && len(lhs) > 1 {
		values = t.destructure(rhs[0], len(lhs), &out)
	} else {
		for i, r := range rhs {
			var typ types.Type
			if obj := t.info.ObjectOf(lhs[i].(*ast.Ident)); obj != nil {
				typ = obj.Type()
			}
			values = append(values, t.exprAs(r, typ).s)
		}
		if len(values) > 1 {
			for i, v := range values {
				if !isAtomic(v) {
					tmp := t.tmp("r")
					out = append(out, fmt.Sprintf("let %s = %s in", tmp, v))
					values[i] = tmp
				}
			}
		}
	}
	for i, l := range lhs {
		id := l.(*ast.Ident)
		if obj := t.info.Defs[id]; obj != nil || id.Name == "_" {
			out = append(out, t.bindNew(id, obj, values[i]))
			continue
		}
		// redeclared variable: plain assignment
		out = append(out, fmt.Sprintf("%s <- %s;", t.varOf(id).name, values[i]))
	}
	return out
}

// destructure binds the results of a multi-valued call or map lookup.
func (t *translator) destructure(call ast.Expr, n int, out *[]string) []string {
	tmps := make([]string, n)
	for i := range tmps {
		tmps[i] = t.tmp("r")
	}
	*out = append(*out, fmt.Sprintf("let (%s) = %s in", strings.Join(tmps, ", "), t.expr(call).s))
	return tmps
}

// assign translates `=`. Go assignments have two phases: the index operands
// on the left and the expressions on the right are evaluated first (in the
// usual order), then the assignments are carried out from left to right.
func (t *translator) assign(s *ast.AssignStmt) []string {
	t.checkOrder(append(append([]ast.Expr{}, s.Lhs...), s.Rhs...)...)
	if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
		return []string{t.store(s.Lhs[0], t.exprAs(s.Rhs[0], t.typeOf(s.Lhs[0])), nil)}
	}
	if line, ok := t.swap(s); ok {
		return []string{line}
	}
	var out []string
	// phase 1
	indexes := make([]*indexedTarget, len(s.Lhs))
	for i, l := range s.Lhs {
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
			base := t.expr(ix.X)
			if mapType(t.typeOf(ix.X)) != nil {
				name := t.tmp("m")
				out = append(out, fmt.Sprintf("let %s = %s in", name, base.s))
				base = pexpr{s: name}
			}
			tmp := t.tmp("l")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, t.expr(ix.Index).s))
			indexes[i] = &indexedTarget{base, pexpr{s: tmp}}
		}
	}
	var values []string
	if len(s.Rhs) == 1 {
		values = t.destructure(s.Rhs[0], len(s.Lhs), &out)
	} else {
		for i, r := range s.Rhs {
			tmp := t.tmp("r")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, t.exprAs(r, t.typeOf(s.Lhs[i])).s))
			values = append(values, tmp)
		}
	}
	// phase 2
	for i, l := range s.Lhs {
		out = append(out, t.store(l, pexpr{s: values[i]}, indexes[i]))
	}
	return beginEnd(out)
}

type indexedTarget struct {
	base, index pexpr
}

// A parallel assignment already evaluated the target in its first phase.
func (t *translator) store(lhs ast.Expr, value pexpr, target *indexedTarget) string {
	switch l := ast.Unparen(lhs).(type) {
	case *ast.Ident:
		if l.Name == "_" {
			return fmt.Sprintf("let _ = %s in ();", value.s)
		}
		return fmt.Sprintf("%s <- %s;", t.varOf(l).name, value.s)
	case *ast.IndexExpr:
		if target == nil {
			target = &indexedTarget{t.expr(l.X), t.expr(l.Index)}
		}
		if mapType(t.typeOf(l.X)) != nil {
			return t.apply("GoMap.put", t.loc(l), target.base, target.index, value).s + ";"
		}
		if _, ok := sliceElem(t.typeOf(l.X)); !ok {
			t.unsupported(l, "assignment to elements of %s is not supported", t.typeOf(l.X))
		}
		return t.sliceSet(l, target.base, target.index, value) + ";"
	default:
		t.unsupported(lhs, "assignment to %s is not supported", types.ExprString(lhs))
	}
	return ""
}

// swap recognises `a[i], a[j] = a[j], a[i]` and uses ArraySwap.swap, whose
// postcondition (exchange) lets the provers conclude permutation properties.
func (t *translator) swap(s *ast.AssignStmt) (string, bool) {
	if len(s.Lhs) != 2 || len(s.Rhs) != 2 {
		return "", false
	}
	l0, ok0 := ast.Unparen(s.Lhs[0]).(*ast.IndexExpr)
	l1, ok1 := ast.Unparen(s.Lhs[1]).(*ast.IndexExpr)
	r0, ok2 := ast.Unparen(s.Rhs[0]).(*ast.IndexExpr)
	r1, ok3 := ast.Unparen(s.Rhs[1]).(*ast.IndexExpr)
	if !ok0 || !ok1 || !ok2 || !ok3 {
		return "", false
	}
	base, ok := ast.Unparen(l0.X).(*ast.Ident)
	if !ok {
		return "", false
	}
	if _, isSlice := sliceElem(t.typeOf(base)); !isSlice {
		return "", false
	}
	same := func(x, y ast.Expr) bool { return types.ExprString(x) == types.ExprString(y) }
	for _, ix := range []*ast.IndexExpr{l1, r0, r1} {
		if id, ok := ast.Unparen(ix.X).(*ast.Ident); !ok || t.info.Uses[id] != t.info.Uses[base] {
			return "", false
		}
	}
	if !same(l0.Index, r1.Index) || !same(l1.Index, r0.Index) || !t.pure(l0.Index) || !t.pure(l1.Index) {
		return "", false
	}
	return t.apply("swap", t.loc(s), pexpr{s: t.varOf(base).name}, t.expr(l0.Index), t.expr(l1.Index)).s + ";", true
}

// pure reports whether an expression has no calls (its value is the same
// wherever it is evaluated within one statement).
func (t *translator) pure(e ast.Expr) bool {
	p := true
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.CallExpr); ok && t.info.Types[n.(ast.Expr)].Value == nil {
			if tv := t.info.Types[n.(*ast.CallExpr).Fun]; !tv.IsType() {
				p = false
			}
		}
		return p
	})
	return p
}

var opAssignTok = map[token.Token]token.Token{
	token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB, token.MUL_ASSIGN: token.MUL,
	token.QUO_ASSIGN: token.QUO, token.REM_ASSIGN: token.REM,
	token.SHL_ASSIGN: token.SHL, token.SHR_ASSIGN: token.SHR,
}

// opAssign translates `x op= y`; x is evaluated only once.
func (t *translator) opAssign(s *ast.AssignStmt) []string {
	op, ok := opAssignTok[s.Tok]
	if !ok {
		t.unsupported(s, "assignment operator %s is not supported", s.Tok)
	}
	t.checkOrder(s.Lhs[0], s.Rhs[0])
	if op == token.ADD && isString(t.typeOf(s.Lhs[0])) {
		right := t.expr(s.Rhs[0])
		return t.update(s.Lhs[0], func(old pexpr) pexpr { return t.apply("Bytes.(++)", "", old, right) })
	}
	t.requireInteger(s.Lhs[0])
	y := t.expr(s.Rhs[0])
	return t.update(s.Lhs[0], func(old pexpr) pexpr { return t.arithOp(op, old, y, s) })
}

// update stores f(old value) into a variable or indexed element.
func (t *translator) update(lhs ast.Expr, f func(pexpr) pexpr) []string {
	switch l := ast.Unparen(lhs).(type) {
	case *ast.Ident:
		v := t.varOf(l)
		return []string{fmt.Sprintf("%s <- %s;", v.name, f(pexpr{s: v.name}).s)}
	case *ast.IndexExpr:
		var out []string
		base := t.expr(l.X)
		if !isAtomic(base.s) {
			tmp := t.tmp("base")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, base.s))
			base = pexpr{s: tmp}
		}
		idx := t.expr(l.Index)
		if !isAtomic(idx.s) {
			tmp := t.tmp("l")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, idx.s))
			idx = pexpr{s: tmp}
		}
		old := pexpr{s: "(" + withLoc(t.loc(l), base.s+"["+idx.s+"]") + ")"}
		if mapType(t.typeOf(l.X)) != nil {
			old = t.mapRead(l, base, idx, false)
		}
		out = append(out, t.store(l, f(old), &indexedTarget{base, idx}))
		return beginEnd(out)
	default:
		t.unsupported(lhs, "assignment to %s is not supported", types.ExprString(lhs))
	}
	return nil
}

// sliceSet renders the store a[i] <- v (operands already translated).
func (t *translator) sliceSet(at ast.Node, base, idx, value pexpr) string {
	loc := t.loc(at)
	return t.combine(func(ops []string) string {
		return "(" + withLoc(loc, "("+ops[0]+"["+ops[1]+"] <- "+ops[2]+")") + ")"
	}, base, idx, value).s
}

func (t *translator) exprStmt(s *ast.ExprStmt) []string {
	call, ok := ast.Unparen(s.X).(*ast.CallExpr)
	if !ok {
		t.unsupported(s, "expression statement is not supported")
	}
	if id, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok && b.Name() == "panic" {
			// A panic must be unreachable.
			return []string{"(" + t.loc(s) + " [@expl:unreachable panic] absurd);"}
		}
	}
	t.checkOrder(call)
	e := t.expr(call)
	if tup, ok := t.typeOf(call).(*types.Tuple); ok && tup.Len() == 0 {
		return []string{e.s + ";"}
	}
	return []string{fmt.Sprintf("let _ = %s in", e.s)}
}

func (t *translator) returnStmt(s *ast.ReturnStmt) []string {
	if t.hasReturnChecks() {
		return t.returnWithChecks(s)
	}
	fs := t.fn
	switch {
	case len(fs.resTypes) == 0:
		return []string{"(return ());"}
	case len(s.Results) == 0:
		// bare return with named results
		var names []string
		for _, v := range fs.results {
			names = append(names, v.name)
		}
		return []string{"(return " + tupleOf(names) + ");"}
	case len(s.Results) == 1:
		t.checkOrder(s.Results[0])
		return []string{"(return " + t.exprAs(s.Results[0], fs.resTypes[0]).s + ");"}
	}
	t.checkOrder(s.Results...)
	var out []string
	var vals []string
	for i, r := range s.Results {
		v := t.exprAs(r, fs.resTypes[i])
		if !isAtomic(v.s) {
			tmp := t.tmp("r")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, v.s))
			v.s = tmp
		}
		vals = append(vals, v.s)
	}
	out = append(out, "(return "+tupleOf(vals)+");")
	if len(out) > 1 {
		return beginEnd(out)
	}
	return out
}

func tupleOf(xs []string) string {
	if len(xs) == 1 {
		return xs[0]
	}
	return "(" + strings.Join(xs, ", ") + ")"
}

// ---------------------------------------------------------------------------
// control flow

func (t *translator) ifStmt(s *ast.IfStmt) []string {
	t.pushScope()
	defer t.popScope()
	var out []string
	if s.Init != nil {
		out = append(out, t.stmt(s.Init)...)
	}
	cond := t.expr(s.Cond)
	out = append(out, "if "+cond.s+" then begin")
	out = append(out, indent(append(t.blockBody(s.Body), "()"))...)
	if s.Else != nil {
		out = append(out, "end else begin")
		var els []string
		if b, ok := s.Else.(*ast.BlockStmt); ok {
			els = t.blockBody(b)
		} else {
			els = t.stmt(s.Else)
		}
		out = append(out, indent(append(els, "()"))...)
	}
	out = append(out, "end;")
	if s.Init != nil {
		return beginEnd(out)
	}
	return out
}

func (t *translator) pushTarget(tg *target) { t.fn.targets = append(t.fn.targets, tg) }
func (t *translator) popTarget()            { t.fn.targets = t.fn.targets[:len(t.fn.targets)-1] }

func (t *translator) innermostLoop() *target {
	for i := len(t.fn.targets) - 1; i >= 0; i-- {
		if t.fn.targets[i].isLoop {
			return t.fn.targets[i]
		}
	}
	return nil
}

func (t *translator) branch(s *ast.BranchStmt) []string {
	find := func(loopOnly bool) (*target, int) {
		for i := len(t.fn.targets) - 1; i >= 0; i-- {
			tg := t.fn.targets[i]
			if s.Label != nil {
				if tg.label == s.Label.Name {
					return tg, i
				}
				continue
			}
			if tg.isLoop || !loopOnly {
				return tg, i
			}
		}
		t.unsupported(s, "%s outside of a loop", s.Tok)
		return nil, -1
	}
	switch s.Tok {
	case token.BREAK:
		tg, index := find(false)
		checks := t.statementExitChecks(token.BREAK, index, nil)
		if tg.isLoop && tg == t.innermostLoop() {
			return append(checks, "break;")
		}
		// break in a switch leaves the switch; break L leaves an outer loop
		if tg.breakExc == "" {
			tg.breakExc = t.newException("Break")
		}
		return append(checks, "(raise "+tg.breakExc+");")
	case token.CONTINUE:
		tg, index := find(true)
		checks := t.statementExitChecks(token.CONTINUE, index, nil)
		if tg == t.innermostLoop() && !tg.hasPost {
			return append(checks, "continue;")
		}
		// Go runs the post statement of the loop on continue; WhyML's
		// continue would skip it.
		if tg.contExc == "" {
			tg.contExc = t.newException("Continue")
		}
		return append(checks, "(raise "+tg.contExc+");")
	}
	t.unsupported(s, "%s is not supported", s.Tok)
	return nil
}

// loopAnnotations renders the invariants and the variant of a loop.
func (t *translator) loopAnnotations(loop ast.Stmt, extra []string, autoVariant string) []string {
	out := extra
	var spec *specir.LoopSpec
	if info := t.astData.TryGetNodeInfo(loop); info != nil {
		spec = info.LoopSpec
	}
	if spec != nil {
		c := &specCtx{scope: t.fn.scope, loop: true}
		for _, inv := range spec.Invariants {
			out = append(out, "invariant { "+t.clause("loop invariant", inv, c)+" }")
		}
		if spec.Variant != nil {
			v := t.term(spec.Variant, c)
			out = append(out, fmt.Sprintf("variant { %s [@expl:loop variant] %s }", t.specLoc(spec.Variant.GetSpan()), t.asInt(v, spec.Variant)))
			autoVariant = ""
		}
		if spec.Assigns.Kind != specir.LocSetNothing || len(spec.Assigns.Vars) > 0 {
			t.warn(loop, "loop assigns clauses are not translated")
		}
	}
	if autoVariant != "" {
		out = append(out, "variant { "+autoVariant+" }")
	}
	return out
}

// loop assembles
//
//	[try] while cond do annotations [try] body [with Continue -> ()]; post done [with Break -> ()]
func loopLines(cond string, annots, body, post []string, tg *target) []string {
	inner := body
	if tg.contExc != "" {
		inner = []string{"try"}
		inner = append(inner, indent(append(body, "()"))...)
		inner = append(inner, "with "+tg.contExc+" -> () end;")
	}
	inner = append(inner, post...)
	loop := []string{"while " + cond + " do"}
	loop = append(loop, indent(annots)...)
	loop = append(loop, indent(append(inner, "()"))...)
	loop = append(loop, "done;")
	if tg.breakExc != "" {
		wrapped := []string{"try"}
		wrapped = append(wrapped, indent(append(loop, "()"))...)
		return append(wrapped, "with "+tg.breakExc+" -> () end;")
	}
	return loop
}

func (t *translator) forStmt(s *ast.ForStmt, label string) []string {
	t.pushScope()
	defer t.popScope()
	var out []string
	if s.Init != nil {
		out = append(out, t.stmt(s.Init)...)
	}
	cond := "true"
	if s.Cond != nil {
		cond = t.expr(s.Cond).s
	}
	annots := t.loopAnnotations(s, nil, "")
	tg := &target{isLoop: true, label: label, hasPost: s.Post != nil}
	t.pushTarget(tg)
	body := t.blockBody(s.Body)
	t.popTarget()
	var post []string
	if s.Post != nil {
		post = t.stmt(s.Post)
	}
	out = append(out, loopLines(cond, annots, body, post, tg)...)
	if s.Init != nil || tg.breakExc != "" {
		return beginEnd(out)
	}
	return out
}

// rangeStmt evaluates the iterable once and uses a bounded counting loop.
func (t *translator) rangeStmt(s *ast.RangeStmt, label string) []string {
	if s.Tok == token.ASSIGN {
		t.unsupported(s, "range loops assigning existing variables are not supported; use :=")
	}
	t.pushScope()
	defer t.popScope()
	var out []string

	xt := t.typeOf(s.X)
	n := t.tmp("n")
	if _, isSlice := sliceElem(xt); isSlice {
		x := t.expr(s.X)
		if !isAtomic(x.s) {
			tmp := t.tmp("rng")
			out = append(out, fmt.Sprintf("let %s = %s in", tmp, x.s))
			x.s = tmp
		}
		out = append(out, fmt.Sprintf("let %s = length %s in", n, x.s))
		elemRead := func(i string) string { return fmt.Sprintf("%s[%s]", x.s, i) }
		return t.rangeLoop(s, label, out, n, nil, elemRead)
	}
	if m := mapType(xt); m != nil {
		if write := t.possibleMapWrite(s.Body, m); write != nil {
			t.unsupported(write, "possible mutation of the map during range is not supported")
		}
		base, keys := t.tmp("rng"), t.tmp("keys")
		out = append(out, "let "+base+" = "+t.expr(s.X).s+" in",
			"let "+keys+" = GoMap.keys "+base+" in",
			"let "+n+" = GoMap.Keys.length "+keys+" in")
		keyRead := func(i string) string { return "(GoMap.Keys.get " + keys + " " + i + ")" }
		elemRead := func(key string) string {
			return "(GoMap.get " + base + " " + key + " " + t.zeroValue(m.Elem(), s) + ")"
		}
		return t.rangeLoop(s, label, out, n, keyRead, elemRead)
	}
	if isInteger(xt) {
		out = append(out, fmt.Sprintf("let %s = %s in", n, t.expr(s.X).s))
		return t.rangeLoop(s, label, out, n, nil, nil)
	}
	t.unsupported(s, "range over %s is not supported", xt)
	return nil
}

// rangeLoop emits the counting loop of a range statement. n is the (already
// bound) number of iterations. For maps the counter selects a key in an
// arbitrary permutation. For slices and integers the counter is the key.
func (t *translator) rangeLoop(s *ast.RangeStmt, label string, out []string, n string, keyRead, elemRead func(string) string) []string {
	var counter string
	if id, ok := s.Key.(*ast.Ident); keyRead == nil && ok && id.Name != "_" {
		obj := t.info.Defs[id]
		if t.fn.assigned[obj] {
			t.unsupported(id, "assigning the range variable %s in the loop body is not supported", id.Name)
		}
		v := t.declare(id, obj)
		v.mutable = true
		counter = v.name
	} else {
		counter = t.tmp("i")
	}
	out = append(out, fmt.Sprintf("let ref %s = 0 in", counter))
	annots := t.loopAnnotations(s, []string{
		fmt.Sprintf("invariant { [@expl:range index] 0 <= %s <= %s }", counter, n),
	}, fmt.Sprintf("%s - %s", n, counter))

	tg := &target{isLoop: true, label: label, hasPost: true}
	t.pushTarget(tg)
	t.pushScope()
	var body []string
	key := counter
	if keyRead != nil {
		key = keyRead(counter)
		if id, ok := s.Key.(*ast.Ident); ok && id.Name != "_" {
			body = append(body, t.bindNew(id, t.info.Defs[id], key))
			key = t.varOf(id).name
		}
	}
	if id, ok := s.Value.(*ast.Ident); ok && id.Name != "_" {
		if elemRead == nil {
			t.unsupported(id, "range over an integer has no value variable")
		}
		body = append(body, t.bindNew(id, t.info.Defs[id], elemRead(key)))
	}
	body = append(body, t.blockBody(s.Body)...)
	t.popScope()
	t.popTarget()

	post := []string{fmt.Sprintf("%s <- %s + 1;", counter, counter)}
	cond := fmt.Sprintf("(%s < %s)", counter, n)
	out = append(out, loopLines(cond, annots, body, post, tg)...)
	return beginEnd(out)
}

// switchStmt translates an expression switch to an if/else chain. The tag is
// evaluated once; cases are tried top to bottom and left to right; default
// runs if no case matches, wherever it appears.
func (t *translator) switchStmt(s *ast.SwitchStmt, label string) []string {
	t.pushScope()
	defer t.popScope()
	var out []string
	if s.Init != nil {
		out = append(out, t.stmt(s.Init)...)
	}
	tag := ""
	var tagType types.Type
	if s.Tag != nil {
		tagType = t.typeOf(s.Tag)
		tag = t.tmp("tag")
		out = append(out, fmt.Sprintf("let %s = %s in", tag, t.expr(s.Tag).s))
	}
	tg := &target{label: label}
	t.pushTarget(tg)
	// A break exits the body abruptly, then the switch completes normally.
	chain := t.withStatementContracts(s.Body, func() []string {
		return t.switchCases(s, tag, tagType)
	})
	t.popTarget()
	if tg.breakExc != "" {
		wrapped := []string{"try"}
		wrapped = append(wrapped, indent(append(chain, "()"))...)
		chain = append(wrapped, "with "+tg.breakExc+" -> () end;")
	}
	return beginEnd(append(out, chain...))
}

func (t *translator) switchCases(s *ast.SwitchStmt, tag string, tagType types.Type) []string {
	var defaultBody []string
	type arm struct {
		cond string
		body []string
	}
	var arms []arm
	for _, st := range s.Body.List {
		cc := st.(*ast.CaseClause)
		for _, b := range cc.Body {
			if br, ok := b.(*ast.BranchStmt); ok && br.Tok == token.FALLTHROUGH {
				t.unsupported(br, "fallthrough is not supported")
			}
		}
		end := cc.End()
		body := t.withStatementContracts(cc, func() []string { return t.block(cc.Body, cc.Colon, end) })
		if cc.List == nil {
			defaultBody = body
			continue
		}
		var conds []string
		for _, e := range cc.List {
			if s.Tag == nil {
				conds = append(conds, t.expr(e).s)
				continue
			}
			if isBool(tagType) {
				v := t.expr(e).s
				conds = append(conds, fmt.Sprintf("(if %s then %s else not %s)", tag, v, v))
				continue
			}
			if isString(tagType) {
				conds = append(conds, t.apply("go_string_equal", "", pexpr{s: tag}, t.expr(e)).s)
				continue
			}
			if !isInteger(tagType) {
				t.unsupported(s.Tag, "switch on %s is not supported", tagType)
			}
			conds = append(conds, t.infix("=", "", pexpr{s: tag}, t.expr(e)).s)
		}
		arms = append(arms, arm{cond: strings.Join(conds, " || "), body: body})
	}
	var chain []string
	for i, a := range arms {
		kw := "if"
		if i > 0 {
			kw = "end else if"
		}
		chain = append(chain, kw+" "+a.cond+" then begin")
		chain = append(chain, indent(append(a.body, "()"))...)
	}
	if len(arms) > 0 {
		chain = append(chain, "end else begin")
		chain = append(chain, indent(append(defaultBody, "()"))...)
		chain = append(chain, "end;")
	} else {
		chain = beginEnd(defaultBody)
	}
	return chain
}
