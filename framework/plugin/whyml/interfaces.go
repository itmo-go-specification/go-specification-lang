package whyml

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// All local interfaces share a representation. Conversions between
// interfaces preserve the tag. go/types checks assignment compatibility.
type variant struct {
	typ types.Type
	tag string
}

func isInterface(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Interface)
	return ok
}

func (t *translator) collectVariants() {
	t.variants = []variant{{types.Typ[types.Int], "BoxInt"}}
	for _, d := range t.astData.File.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, sp := range g.Specs {
			s := sp.(*ast.TypeSpec)
			if s.Assign.IsValid() || s.TypeParams != nil || s.Name.Name == "_" {
				continue
			}
			typ := t.info.Defs[s.Name].Type()
			if types.Identical(typ.Underlying(), types.Typ[types.Int]) {
				t.variants = append(t.variants, variant{typ, fmt.Sprintf("BoxNamed%d", len(t.variants))})
			}
		}
	}
}

func (t *translator) tag(typ types.Type) string {
	for _, v := range t.variants {
		if types.Identical(v.typ, typ) {
			return v.tag
		}
	}
	return ""
}

func (t *translator) box(to types.Type, e ast.Expr) pexpr {
	from := t.typeOf(e)
	if !isInterface(to) {
		return t.expr(e)
	}
	t.boxed = true
	if from == types.Typ[types.UntypedNil] {
		return pexpr{s: "BoxNil"}
	}
	if isInterface(from) {
		return t.expr(e)
	}
	tag := t.tag(types.Default(from))
	if tag == "" {
		t.unsupported(e, "conversion from %s to %s is not supported", from, to)
	}
	return t.apply(tag, "", t.expr(e))
}

func (t *translator) destination(l ast.Expr) types.Type {
	if id, ok := ast.Unparen(l).(*ast.Ident); ok {
		if o := t.info.ObjectOf(id); o != nil {
			return o.Type()
		}
	}
	return t.typeOf(l)
}

func (t *translator) assertion(e *ast.TypeAssertExpr) pexpr {
	tag := t.tag(t.typeOf(e.Type))
	if tag == "" {
		t.unsupported(e, "unsupported asserted type")
	}
	t.boxed = true
	x := t.expr(e.X)
	good, bad := "payload", t.loc(e)+" absurd"
	if _, ok := t.typeOf(e).(*types.Tuple); ok {
		good, bad = "(payload, true)", "(0, false)"
	}
	return pexpr{s: fmt.Sprintf("(match %s with | %s payload -> %s | _ -> %s end)", x.s, tag, good, bad), call: x.call}
}

func (t *translator) methodTargets(c *ast.CallExpr) map[string]*types.Func {
	s, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	sel := t.info.Selections[s]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	if !isInterface(sel.Recv()) {
		return map[string]*types.Func{"": sel.Obj().(*types.Func)}
	}
	targets := map[string]*types.Func{}
	iface := sel.Recv().Underlying().(*types.Interface)
	for _, v := range t.variants {
		if types.Implements(v.typ, iface) {
			m := types.NewMethodSet(v.typ).Lookup(sel.Obj().Pkg(), sel.Obj().Name())
			targets[v.tag] = m.Obj().(*types.Func)
		}
	}
	return targets
}

func (t *translator) methodCall(c *ast.CallExpr, targets map[string]*types.Func) pexpr {
	s := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	var b strings.Builder
	b.WriteString("(")
	bind := func(e ast.Expr) string {
		tmp := t.tmp("arg")
		fmt.Fprintf(&b, "let %s = %s in ", tmp, t.expr(e).s)
		return tmp
	}
	recv := bind(s.X)
	var args string
	for _, a := range c.Args {
		args += " " + bind(a)
	}
	invoke := func(f *types.Func, r string) string {
		name := t.funcNames[f]
		if name == "" || t.concurrent[f] {
			t.unsupported(c, "unsupported method %s", f.Name())
		}
		return fmt.Sprintf("(%s %s %s%s)", t.loc(c), name, r, args)
	}
	if f := targets[""]; f != nil {
		b.WriteString(invoke(f, recv))
	} else {
		t.boxed = true
		fmt.Fprintf(&b, "match %s with ", recv)
		for _, v := range t.variants {
			if f := targets[v.tag]; f != nil {
				fmt.Fprintf(&b, "| %s payload -> %s ", v.tag, invoke(f, "payload"))
			}
		}
		fmt.Fprintf(&b, "| _ -> %s absurd end", t.loc(c))
	}
	return pexpr{s: b.String() + ")", call: true}
}
