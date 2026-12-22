package whyml

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// A map is a shared mutable object. The finite domain distinguishes missing
// keys from keys holding the zero value. State the observable effects of
// each update explicitly so provers need not unfold the polymorphic Fmap.
const mapPrelude = `  scope GoMap
    use fmap.Fmap as F

    type t 'k 'v = private {
      is_nil: bool;
      mutable ghost data: F.fmap 'k 'v
    } invariant { is_nil -> data = F.empty }

    predicate has (m: t 'k 'v) (k: 'k) = not m.is_nil /\ F.mem k m.data
    function get (m: t 'k 'v) (k: 'k) (zero: 'v) : 'v =
      if has m k then F.find k m.data else zero
    function length (m: t 'k 'v) : int = if m.is_nil then 0 else F.size m.data

    val create (nil_map: bool) (_hint: int) : t 'k 'v
      ensures { result.is_nil = nil_map /\ result.data = F.empty }
      ensures { length result = 0 /\ forall k. not (has result k) }
    val get (m: t 'k 'v) (k: 'k) (zero: 'v) : 'v
      ensures { result = get m k zero }
    val lookup (m: t 'k 'v) (k: 'k) (zero: 'v) : ('v, bool)
      returns { (v, ok) -> v = get m k zero /\ (ok <-> has m k) }
    val length (m: t 'k 'v) : int
      ensures { result = length m }

    val put (m: t 'k 'v) (k: 'k) (v: 'v) : unit
      requires { [@expl:assignment to non-nil map] not m.is_nil }
      writes { m }
      ensures { m.data = F.add k v (old m.data) }
      ensures { has m k /\ forall zero. get m k zero = v }
      ensures { length m = old (length m) + (if old (has m k) then 0 else 1) }
      ensures { forall j. j <> k -> (has m j <-> old (has m j)) }
      ensures { forall j zero. j <> k -> get m j zero = old (get m j zero) }
    val remove (m: t 'k 'v) (k: 'k) : unit
      writes { m }
      ensures { m.data = F.remove k (old m.data) }
      ensures { not (has m k) }
      ensures { length m = old (length m) - (if old (has m k) then 1 else 0) }
      ensures { forall j. j <> k -> (has m j <-> old (has m j)) }
      ensures { forall j zero. j <> k -> get m j zero = old (get m j zero) }
    val clear (m: t 'k 'v) : unit
      writes { m }
      ensures { m.data = F.empty }
      ensures { length m = 0 /\ forall k. not (has m k) }

    use seq.Seq as Keys
    val keys (m: t 'k 'v) : Keys.seq 'k
      ensures { Keys.length result = length m }
      ensures { forall i. 0 <= i < length m -> has m (Keys.get result i) }
      ensures { forall i j. 0 <= i < j < length m -> Keys.get result i <> Keys.get result j }
      ensures { forall k. has m k -> exists i. 0 <= i < length m /\ Keys.get result i = k }
  end
`

func mapType(typ types.Type) *types.Map {
	if typ == nil {
		return nil
	}
	m, _ := typ.Underlying().(*types.Map)
	return m
}

func (t *translator) mapCreate(typ types.Type, at ast.Node, nilMap bool, hint pexpr) pexpr {
	// The size hint has no observable effect, but evaluating it may have one.
	return pexpr{
		s:    fmt.Sprintf("(GoMap.create %t %s : %s)", nilMap, hint.s, t.whyType(typ, at)),
		call: hint.call,
	}
}

func (t *translator) mapLiteral(e *ast.CompositeLit) pexpr {
	name := t.tmp("lit")
	init := t.mapCreate(t.typeOf(e), e, false, pexpr{s: "0"})
	parts := []string{"let " + name + " = " + init.s + " in"}
	call := false
	for _, element := range e.Elts {
		pair := element.(*ast.KeyValueExpr)
		put := t.apply("GoMap.put", t.loc(pair), pexpr{s: name}, t.expr(pair.Key), t.expr(pair.Value))
		parts = append(parts, put.s+";")
		call = call || put.call
	}
	return pexpr{s: "(" + strings.Join(parts, " ") + " " + name + ")", call: call}
}

func (t *translator) mapRead(ix *ast.IndexExpr, base, key pexpr, commaOK bool) pexpr {
	fn := "GoMap.get"
	if commaOK {
		fn = "GoMap.lookup"
	}
	zero := t.zeroValue(mapType(t.typeOf(ix.X)).Elem(), ix)
	return t.apply(fn, "", base, key, pexpr{s: zero})
}

func (t *translator) mapKey(m *types.Map, expr specir.Expr, c *specCtx) string {
	key := t.term(expr, c)
	switch {
	case isInteger(m.Key()) && t.isNumeric(key), isString(m.Key()) && t.isString(key):
		return key.s
	case isBool(m.Key()) && t.isBoolean(key):
		return t.asBoolTerm(key)
	}
	t.specErr(expr, "expected map key of type %s", m.Key())
	return ""
}

func (t *translator) specMap(v sval, expr specir.Expr) *types.Map {
	m := mapType(v.goTyp)
	if m == nil {
		t.specErr(expr, "map expected in %s", specir.Format(expr))
	}
	return m
}

// A write through an alias can change which keys a range loop visits.
// Conservatively include calls receiving a map of the same underlying type.
func (t *translator) possibleMapWrite(body *ast.BlockStmt, m *types.Map) ast.Expr {
	var write ast.Expr
	check := func(e ast.Expr) {
		if typ := mapType(t.typeOf(e)); typ != nil && types.Identical(typ, m) {
			write = e
		}
	}
	checkStore := func(e ast.Expr) {
		if ix, ok := ast.Unparen(e).(*ast.IndexExpr); ok {
			check(ix.X)
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				checkStore(lhs)
			}
		case *ast.IncDecStmt:
			checkStore(n.X)
		case *ast.CallExpr:
			if t.info.Types[n.Fun].IsBuiltin() {
				switch types.ExprString(ast.Unparen(n.Fun)) {
				case "delete", "clear":
					check(n.Args[0])
				}
			} else if !t.info.Types[n.Fun].IsType() {
				for _, arg := range n.Args {
					check(arg)
				}
			}
		}
		return write == nil
	})
	return write
}
