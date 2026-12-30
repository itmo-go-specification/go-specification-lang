package whyml

import (
	"path/filepath"
	"regexp"
	"testing"
)

func proveInterfaceFixture(t *testing.T, file string, cfg ProveConfig) []GoalResult {
	t.Helper()
	src := interfaceSource(t, file)
	tr, err := Translate(src, Options{SourcePath: sourceName(src)})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Diagnostics) != 0 {
		t.Fatalf("interface translation failed: %+v", tr.Diagnostics)
	}
	if forbidden := regexp.MustCompile(`\b(assume|axiom|diverges|val)\b`).FindString(tr.Module); forbidden != "" {
		t.Fatalf("unexpected %q in closed example:\n%s", forbidden, tr.Module)
	}
	writeFixture(t, "out.mlw", tr.Module)
	cfg.Provers = []string{"z3"}
	goals, err := Prove(t.Context(), cfg, "out.mlw")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range goals {
		t.Logf("%s %v %v", g, g.Answers, g.Times)
	}
	return goals
}

func TestInterfaceAcceptancePositive(t *testing.T) {
	cfg := NewWhyMLPlugin().prover
	cfg.NoSplit = true // One complete VC per method or function.
	cfg.Expected = map[string]int{
		"keep_pick'vc": 1, "replace_pick'vc": 1, "choose'vc": 1,
		"copy'vc": 1, "guard'vc": 1, "extract'vc": 1,
	}
	for _, g := range proveInterfaceFixture(t, "positive/dispatch.go", cfg) {
		if !g.Proved {
			t.Errorf("%s: expected Valid, got %v", g, g.Answers)
		}
	}
}

func TestInterfaceAcceptanceNegative(t *testing.T) {
	// Split so a failure in an unrelated obligation cannot mask the target.
	want := map[string]int{
		"wrongResult'vc": 12, // postcondition
		"badArgument'vc": 20, // precondition of Replace.Pick
		"nilCall'vc":     25, // nil interface
		"wrongType'vc":   30, // dynamic type Replace, not int
	}
	methodProved := false
	cfg := NewWhyMLPlugin().prover
	cfg.Expected = map[string]int{"replace_pick'vc": 1, "wrongResult'vc": 2, "badArgument'vc": 1, "nilCall'vc": 1, "wrongType'vc": 1}
	for _, g := range proveInterfaceFixture(t, "negative/failures.go", cfg) {
		if g.Proved {
			methodProved = methodProved || g.Goal == "replace_pick'vc"
			continue
		}
		// Go witnesses are checked in TestInterfaceCounterexamples. Why3
		// reports Z3's sat response as an unresolved goal.
		line, ok := want[g.Goal]
		if !ok || filepath.Base(g.File) != "failures.go" || g.Line != line || g.Answers["z3"] != "Unknown (sat)" {
			t.Errorf("unexpected unresolved VC: %s %v", g, g.Answers)
		}
		delete(want, g.Goal)
	}
	if !methodProved || len(want) != 0 {
		t.Errorf("Replace.Pick proved: %v, missing violations: %v", methodProved, want)
	}
}

func TestInterfaceAssignments(t *testing.T) {
	module, diags := translateSource(t, `package p
type V int
type Alias = V
type Reader interface { Read() int }
/*@ ensures value: \result == v; */
func (v V) Read() int { return int(v) }
/*@ ensures value: \result == n; */
func use(n int) int {
 var a Reader = Reader(Alias(n))
 var b Reader = nil
 a,b=b,a
 if nil != a {return 1}
 var v any = b
 x,ok:=v.(Alias)
 if !ok {return 2}
 b=nil
 return x.Read()
}`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	writeFixture(t, "check.mlw", module)
	cfg := NewWhyMLPlugin().prover
	cfg.Provers = []string{"z3"}
	cfg.NoSplit = true
	cfg.Expected = map[string]int{"v_read'vc": 1, "use_'vc": 1}
	goals, err := Prove(t.Context(), cfg, "check.mlw")
	if err != nil {
		t.Fatalf("%v\n%s", err, module)
	}
	for _, g := range goals {
		t.Log(g.Goal, g.Answers, g.Times)
		if !g.Proved {
			t.Error(g)
		}
	}
}
