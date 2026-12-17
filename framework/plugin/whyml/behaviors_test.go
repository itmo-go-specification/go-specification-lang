package whyml

import (
	"strings"
	"testing"
)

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
		{"result", `\result > 0`, `\result is only allowed in ensures clauses`},
		{"named result", "out > 0", `unknown identifier "out"`},
		{"old", `\old(x) > 0`, `\old is only allowed in ensures clauses and loop invariants`},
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
