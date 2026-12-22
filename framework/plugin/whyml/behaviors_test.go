package whyml

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBehaviorCoverageAndDisjointness(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@
requires x >= 0;
behavior low:
    assumes x < 10;
    assumes y > 0;
    requires x > 2;
behavior high:
    assumes x >= 10;
behavior fallback:
    ensures \result == x;
complete behaviors low, high;
complete behaviors fallback;
disjoint behaviors;
disjoint behaviors high, fallback;
*/
func f(x, y int) int { return x }
`)
	if len(diags) != 0 || strings.Count(got, "goal ") != 6 {
		t.Fatalf("expected two coverage and four pairwise goals: %+v\n%s", diags, got)
	}
	const prefix = "forall x: int, y: int. (x >= 0) -> "
	assertContains(t, got,
		"[@expl:complete behaviors] "+prefix+`(((x < 10) /\ (y > 0)) \/ (x >= 10))`,
		"[@expl:complete behaviors] "+prefix+"(true)",
		"[@expl:disjoint behaviors low high] "+prefix+`(not (((x < 10) /\ (y > 0)) /\ (x >= 10)))`,
		"[@expl:disjoint behaviors low fallback] "+prefix+`(not (((x < 10) /\ (y > 0)) /\ true))`,
		"[@expl:disjoint behaviors high fallback] "+prefix+`(not ((x >= 10) /\ true))`)
}

func TestBehaviorClausesWithoutParameters(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@ behavior always: ensures \true; complete behaviors; disjoint behaviors always; */
func f() {}
`)
	if len(diags) != 0 || strings.Count(got, "goal ") != 1 {
		t.Fatalf("unexpected goals or diagnostics: %+v\n%s", diags, got)
	}
	assertContains(t, got, "[@expl:complete behaviors] (true)")
}

func TestBehaviorClauseInvalidNames(t *testing.T) {
	for _, tc := range []struct{ clause, want string }{
		{"complete behaviors missing;", `unknown behavior "missing"`},
		{"disjoint behaviors a, a;", `duplicate behavior "a"`},
		{"behavior a: assumes x < 0; complete behaviors;", `duplicate behavior "a"`},
	} {
		t.Run(tc.clause, func(t *testing.T) {
			got, diags := translateSource(t, `package p
/*@
behavior a: assumes x > 0;
`+tc.clause+`
*/
func f(x int) {}
`)
			if len(diags) != 1 || diags[0].Warning || diags[0].Pos.Line != 4 ||
				!strings.Contains(diags[0].Message, tc.want) {
				t.Fatalf("expected %q on line 4, got %+v", tc.want, diags)
			}
			assertContains(t, got, "(* f: not translated:")
		})
	}
}

func TestWhy3BehaviorClauses(t *testing.T) {
	if _, err := exec.LookPath("why3"); err != nil {
		t.Skip("why3 not installed")
	}
	// The first partition covers all allowed inputs. The second misses zero.
	// The third overlaps at zero despite the local requires excluding it.
	const src = `package p
/*@
requires len(a) > 0;
requires a[0] >= 0;
behavior zero: assumes a[0] == 0;
behavior positive: assumes a[0] > 0;
complete behaviors;
disjoint behaviors;
*/
func valid(a []int) {}
/*@
behavior left: assumes x < 0;
behavior right: assumes x > 0;
complete behaviors left, right;
disjoint behaviors;
*/
func gap(x int) {}
/*@
behavior left: assumes x <= 0; requires x < 0;
behavior right: assumes x >= 0;
complete behaviors;
disjoint behaviors left, right;
*/
func overlap(x int) {}
`
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, "input.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Translate(parseAndBind(t, path), Options{SourcePath: "input.go"})
	if err != nil || len(res.Diagnostics) != 0 {
		t.Fatalf("translation failed: %v, %+v", err, res)
	}
	mlw := filepath.Join(dir, "out.mlw")
	if err := os.WriteFile(mlw, []byte(res.Module), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := NewWhyMLPlugin().prover
	cfg.Timeout = 2
	goals, err := Prove(t.Context(), cfg, mlw)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]bool{7: true, 8: true, 14: false, 15: true, 21: true, 22: false}
	for _, g := range goals {
		if proved, ok := want[g.Line]; !ok || g.Proved != proved {
			t.Errorf("unexpected goal: %+v", g)
		}
		delete(want, g.Line)
	}
	if len(want) > 0 {
		t.Errorf("missing goals: %v", want)
	}
}

func TestBehaviorMultipleAssumptionsAndClauses(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@
behavior bounded:
    assumes x > 0;
    assumes y > 0;
    requires upper: x < 100;
    requires y < 100;
    ensures sum: \result == x + y;
    ensures \result > 0;
*/
func add(x, y int) int { return x + y }
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	// Each clause has the same guard. Assumptions are not preconditions.
	if strings.Count(got, "requires {") != 2 || strings.Count(got, "ensures {") != 2 {
		t.Fatalf("unexpected number of contract clauses:\n%s", got)
	}
	assertContains(t, got,
		`requires { [@expl:requires behavior bounded upper] ((x > 0) /\ (y > 0) -> (x < 100)) }`,
		`requires { [@expl:requires behavior bounded] ((x > 0) /\ (y > 0) -> (y < 100)) }`,
		`ensures { [@expl:ensures behavior bounded sum] ((old ((x > 0) /\ (y > 0))) -> (result = (x + y))) }`,
		`ensures { [@expl:ensures behavior bounded] ((old ((x > 0) /\ (y > 0))) -> (result > 0)) }`)
}

func TestBehaviorOverlappingAndUnconditional(t *testing.T) {
	got, _ := translateSource(t, `package p
/*@
requires x >= 0;
ensures \result >= 0;
behavior positive:
    assumes x > 0;
    requires x < 50;
    ensures \result > 0;
behavior small:
    assumes x < 10;
    ensures \result < 10;
behavior always:
    requires x < 100;
    ensures \result == x;
*/
func identity(x int) int { return x }
`)
	// For 0 < x < 10 both guarded postconditions apply.
	assertContains(t, got,
		"requires { [@expl:requires] (x >= 0) }",
		"ensures { [@expl:ensures] (result >= 0) }",
		"requires { [@expl:requires behavior positive] ((x > 0) -> (x < 50)) }",
		"ensures { [@expl:ensures behavior positive] ((old ((x > 0))) -> (result > 0)) }",
		"ensures { [@expl:ensures behavior small] ((old ((x < 10))) -> (result < 10)) }",
		"requires { [@expl:requires behavior always] (x < 100) }",
		"ensures { [@expl:ensures behavior always] (result = x) }")
}

func TestBehaviorUsesEntryStateForActivation(t *testing.T) {
	got, _ := translateSource(t, `package p
/*@
requires len(a) > 0;
behavior zero:
    assumes a[0] == 0;
    ensures a[0] == \old(a[0]) + 1;
*/
func increment(a []int) { a[0] = a[0] + 1 }
`)
	// Only the guard and explicit \old read the state before the write.
	assertContains(t, got,
		"ensures { [@expl:ensures behavior zero] ((old ((a[0] = 0))) -> (a[0] = ((old a[0]) + 1))) }")
}

func TestBehaviorTupleDoesNotShadowParameter(t *testing.T) {
	got, _ := translateSource(t, `package p
/*@
behavior positive:
    assumes result0 > 0;
    ensures first == result0;
    ensures \result_1 == 0;
*/
func pair(result0 int) (first, second int) { return result0, 0 }
`)
	assertContains(t, got,
		"let pair (result01: int) : (int, int)",
		"returns { (result0, result1) -> [@expl:ensures behavior positive] ((old ((result01 > 0))) -> (result0 = result01)) }",
		"returns { (result0, result1) -> [@expl:ensures behavior positive] ((old ((result01 > 0))) -> (result1 = 0)) }")
}

func TestBehaviorInvalidAssumptions(t *testing.T) {
	for _, tc := range []struct{ name, assumption, want string }{
		{"result", `\result > 0`, `\result is only allowed in function ensures and statement returns clauses`},
		{"named result", "out > 0", `unknown identifier "out"`},
		{"old", `\old(x) > 0`, `\old is only allowed in postconditions and loop invariants`},
		{"integer", "x", "predicate expected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := translateSource(t, `package p
/*@
behavior invalid:
    assumes `+tc.assumption+`;
    ensures \result == x;
*/
func f(x int) (out int) { return x }
`)
			if len(diags) != 1 || diags[0].Warning || diags[0].Pos.Line != 4 ||
				!strings.Contains(diags[0].Message, tc.want) {
				t.Fatalf("expected error %q on line 4, got %+v", tc.want, diags)
			}
			assertContains(t, got, "(* f: not translated:")
		})
	}
}
