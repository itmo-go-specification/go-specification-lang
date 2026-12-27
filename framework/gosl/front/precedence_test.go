package front

import (
	"encoding/json"
	"testing"

	specir "gpma/framework/gosl/ir"
)

func TestStatementContractJSONRoundTrip(t *testing.T) {
	text := `/*@ breaks done: i == 2; continues i == 1; returns \result == i; */`
	spec, err := BuildSpecModule([]RawSpecBlock{{
		Text:  text,
		Start: specir.Position{File: "test.go", Line: 1, Column: 1},
		End:   specir.Position{File: "test.go", Offset: len(text)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.StatementContracts) != 1 || len(spec.FuncContracts) != 0 {
		t.Fatalf("expected one statement contract, got %+v", spec)
	}
	encoded, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var decoded specir.SpecModule
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	c := decoded.StatementContracts[0]
	for _, tc := range []struct {
		clauses []specir.NamedPredicate
		label   string
		want    string
	}{
		{c.Breaks, "done", "(i == 2)"},
		{c.Continues, "", "(i == 1)"},
		{c.Returns, "", `(\result == i)`},
	} {
		if len(tc.clauses) != 1 || tc.clauses[0].Label != tc.label || specir.Format(tc.clauses[0].Expr) != tc.want {
			t.Errorf("unexpected clause %+v, want %q", tc.clauses, tc.want)
		}
	}
}

// parseRequires parses `/*@ requires <pred>; */` and returns the predicate.
func parseRequires(t *testing.T, pred string) specir.Expr {
	t.Helper()
	text := "/*@ requires " + pred + "; */"
	block := RawSpecBlock{
		Text:  text,
		Start: specir.Position{File: "test.go", Line: 1, Column: 1},
		End:   specir.Position{File: "test.go", Offset: len(text), Line: 1, Column: len(text) + 1},
	}
	t.Chdir(t.TempDir()) // the builder dumps debug JSON into the working directory
	spec, _ := BuildSpecModule([]RawSpecBlock{block})
	if len(spec.FuncContracts) != 1 || len(spec.FuncContracts[0].Requires) != 1 {
		t.Fatalf("expected one requires clause for %q, got %+v", pred, spec.FuncContracts)
	}
	return spec.FuncContracts[0].Requires[0].Expr
}

func TestExpressionPrecedence(t *testing.T) {
	cases := []struct{ in, want string }{
		// term-level arithmetic precedence and associativity
		{`x == a + b * c`, `(x == (a + (b * c)))`},
		{`x == a * b + c`, `(x == ((a * b) + c))`},
		{`x == a - b - c`, `(x == ((a - b) - c))`},
		{`x == a / b * c`, `(x == ((a / b) * c))`},
		{`x == -a * b`, `(x == ((-a) * b))`},
		{`x == -a[i]`, `(x == (-a[i]))`},
		{`x == (a + b) * c`, `(x == ((a + b) * c))`},
		{`x == (n) - 1`, `(x == (n - 1))`},
		{`x == a + b << 1`, `(x == ((a + b) << 1))`},
		{`x == (a | b & c)`, `(x == (a | (b & c)))`},
		{`x == a[i + 1] - a[i]`, `(x == (a[(i + 1)] - a[i]))`},
		{`x == len(a) - 1`, `(x == (len(a) - 1))`},
		// relational chains
		{`0 <= i < n`, `((0 <= i) && (i < n))`},
		{`0 <= i <= j < n`, `(((0 <= i) && (i <= j)) && (j < n))`},
		// predicate-level precedence
		{`\let n = 2; n > 0 && n < 3`, `(\let n = 2; ((n > 0) && (n < 3)))`},
		{`(\let n = 2; n + 1) == 3`, `((\let n = 2; (n + 1)) == 3)`},
		{`a < b && c < d`, `((a < b) && (c < d))`},
		{`p(x) || q(x) && r(x)`, `(p(x) || (q(x) && r(x)))`},
		{`!p(x) && q(x)`, `((!p(x)) && q(x))`},
		{`p(x) ==> q(x) ==> r(x)`, `(p(x) ==> (q(x) ==> r(x)))`},
		{`p(x) && q(x) ==> r(x) || s(x)`, `((p(x) && q(x)) ==> (r(x) || s(x)))`},
		{`p(x) ^^ q(x) || r(x)`, `((p(x) ^^ q(x)) || r(x))`},
		{`flag && !done`, `(flag && (!done))`},
		{`\forall integer k; 0 <= k < n ==> a[k] <= a[k + 1]`,
			`(\forall integer k; (((0 <= k) && (k < n)) ==> (a[k] <= a[(k + 1)])))`},
		{`\forall integer k, l; 0 <= k <= l < n ==> a[k] <= a[l]`,
			`(\forall integer k, integer l; ((((0 <= k) && (k <= l)) && (l < n)) ==> (a[k] <= a[l])))`},
		{`\result == (x >= 0 ? x : -x)`, `(\result == ((x >= 0) ? x : (-x)))`},
		{`\result == ((x >= 0) ? x : -x)`, `(\result == ((x >= 0) ? x : (-x)))`},
		{`\result == \old(x) + 1`, `(\result == (\old(x) + 1))`},
	}
	for _, tc := range cases {
		got := specir.Format(parseRequires(t, tc.in))
		if got != tc.want {
			t.Errorf("%s\n  got:  %s\n  want: %s", tc.in, got, tc.want)
		}
	}
}

func TestNamedPredicates(t *testing.T) {
	cases := []struct{ in, label, want string }{
		{`bound: 0 <= i < n`, "bound", `((0 <= i) && (i < n))`},
		// the label must not be attached to the first term
		{`bound: 0 <= x`, "bound", `(0 <= x)`},
		{`permuted: permutation(\old(a), a)`, "permuted", `permutation(\old(a), a)`},
		{`sorted: \forall integer k; 0 <= k < n ==> a[k] <= a[k + 1]`, "sorted",
			`(\forall integer k; (((0 <= k) && (k < n)) ==> (a[k] <= a[(k + 1)])))`},
	}
	for _, tc := range cases {
		text := "/*@ requires " + tc.in + "; */"
		block := RawSpecBlock{Text: text, End: specir.Position{Offset: len(text)}}
		t.Chdir(t.TempDir())
		spec, _ := BuildSpecModule([]RawSpecBlock{block})
		np := spec.FuncContracts[0].Requires[0]
		if np.Label != tc.label || specir.Format(np.Expr) != tc.want {
			t.Errorf("%s\n  got:  %q %s\n  want: %q %s", tc.in, np.Label, specir.Format(np.Expr), tc.label, tc.want)
		}
	}
}

func TestExitClausesJSONRoundTrip(t *testing.T) {
	const text = `/*@ exits code: \exit_status == 7;
		behavior zero: assumes x == 0; exits \exit_status == x; */`
	block := RawSpecBlock{Text: text, Start: specir.Position{File: "test.go", Line: 1, Column: 1}}
	stmt := block
	stmt.InFunction = true
	spec, err := BuildSpecModule([]RawSpecBlock{block, stmt})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.FuncContracts) != 1 || len(spec.StatementContracts) != 1 {
		t.Fatalf("unexpected contracts: %+v", spec)
	}
	p := spec.FuncContracts[0].Exits[0]
	if text[p.StartPos.Offset:p.EndPos.Offset] != `exits code: \exit_status == 7;` {
		t.Fatalf("wrong clause positions: %+v", p)
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	var decoded specir.SpecModule
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	f, s := decoded.FuncContracts[0], decoded.StatementContracts[0]
	for _, clauses := range [][]specir.NamedPredicate{f.Exits, s.Exits} {
		if len(clauses) != 1 || clauses[0].Label != "code" || specir.Format(clauses[0].Expr) != `(\exit_status == 7)` {
			t.Fatalf("lost exits clause: %s", raw)
		}
	}
	for _, clauses := range [][]specir.NamedPredicate{f.Behaviors[0].Exits, s.Behaviors[0].Exits} {
		if len(clauses) != 1 || specir.Format(clauses[0].Expr) != `(\exit_status == x)` {
			t.Fatalf("lost behavior exits: %s", raw)
		}
	}
}
