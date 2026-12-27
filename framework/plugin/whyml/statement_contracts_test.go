package whyml

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func TestStatementContractNormalExit(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@ requires x >= 0; ensures \result == x + 1; */
func increment(x int) int {
    /*@ requires before: x >= 0; ensures after: x == \old(x) + 1; */
    x++
    //@ requires ready: x > 0;
    //@ returns \result == x;
    return x
}
/*@ ensures \result == 0; */
func zero() int { return 0 }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	flat := strings.Join(strings.Fields(got), " ")
	assertContains(t, flat,
		"requires { [@expl:requires] (x >= 0) }",
		"assert { [@expl:requires before] (x1 >= 0) }; x1 <- (x1 + 1); assert { [@expl:ensures after] (x1 = ((x1 at Stmt1) + 1)) };",
		"assert { [@expl:requires ready] (x1 > 0) };",
		"[@expl:returns]", "ensures { [@expl:ensures] (result = 0) }")
}

func TestStatementContractSwitchBody(t *testing.T) {
	got, diags := translateSource(t, `package p
func f(x int) int {
    /*@ breaks outer: \false; ensures done: x >= 0; */
    switch x /*@ breaks inner: x == 0; returns \result == x; ensures normal: x > 0; */ {
    case 0: break
    case -1: return x
    default: x = 1
    }
    return 0
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	flat := strings.Join(strings.Fields(got), " ")
	assertContains(t, flat,
		"[@expl:breaks inner] (x1 = 0) }; (raise Break);",
		"[@expl:returns]", "[@expl:ensures normal] (x1 > 0) }; () with Break -> () end;",
		"[@expl:ensures done] (x1 >= 0)")
	if strings.Contains(got, "breaks outer") || strings.Count(got, "[@expl:returns]") != 1 {
		t.Fatal(got)
	}
}

func TestStatementContractQuantifierCapture(t *testing.T) {
	got, diags := translateSource(t, `package p
func f(x int) int {
    /*@ returns \exists integer r2, x1; r2 == 42 && \result == 42 && x1 != x; */
    { x = 1; return 0 }
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "let r2 = 0 in", "exists r21: int, x11: int.", "(r21 = 42)", "(r2 = 42)", "(x11 <> x1)")
}

func TestStatementContractUnusedExitDiagnostics(t *testing.T) {
	for _, tc := range []struct{ clause, want string }{
		{`breaks missing == 1;`, `unknown identifier "missing"`},
		{`continues \result == 1;`, `\result is only allowed`},
		{`returns \result_1 == 1;`, `\result_1 does not exist`},
		{`behavior b: assumes x > 0; returns \old(\result) == x;`, `\result has no value at statement entry`},
	} {
		t.Run(tc.clause, func(t *testing.T) {
			_, diags := translateSource(t, "package p\nfunc f(x int) int {\n/*@ "+tc.clause+" */\nx++\nreturn x\n}")
			if len(diags) != 1 || diags[0].Warning || diags[0].Pos.Line != 3 || !strings.Contains(diags[0].Message, tc.want) {
				t.Fatalf("want %q at line 3, got %+v", tc.want, diags)
			}
		})
	}
}

func TestStatementContractAbruptExits(t *testing.T) {
	got, diags := translateSource(t, `package p
func f(n int) int {
    for i := 0; i < n; i++ {
        /*@
          requires i >= 0;
          breaks stopped: i == 2;
          continues skipped: i == 1;
          returns done: \result == i;
          ensures i == 0;
        */
        {
            if i == 1 { continue }
            if i == 2 { break }
            if i > 2 { return i }
        }
    }
    return n
}
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	// Ignore indentation when comparing adjacent statements across nested blocks.
	flat := strings.Join(strings.Fields(got), " ")
	assertContains(t, flat,
		"assert { [@expl:requires] (i >= 0) };",
		"assert { [@expl:continues skipped] (i = 1) }; (raise Continue);",
		"assert { [@expl:breaks stopped] (i = 2) }; break;",
		"assert { [@expl:returns done] (r2 = i) }; (return r2);",
		"assert { [@expl:ensures] (i = 0) };",
		"with Continue -> () end;",
		"i <- (i + 1);")
}

func TestStatementContractTargets(t *testing.T) {
	got, diags := translateSource(t, `package p
func f(n int) {
    Outer: for i := 0; i < n; i++ {
        /*@ breaks outerBreak: n == 1; continues outerContinue: n > 1; */
        {
            for n > 2 {
                if i == 1 { break Outer }
                if i == 2 { continue Outer }
                //@ breaks innerBreak: n > 2;
                break
            }
            switch n {
            case 1: break
            }
        }
        break
    }
}
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	for _, label := range []string{"breaks outerBreak", "continues outerContinue", "breaks innerBreak"} {
		if n := strings.Count(got, "[@expl:"+label+"]"); n != 1 {
			t.Errorf("expected one check for %s, got %d:\n%s", label, n, got)
		}
	}
	assertContains(t, got, "[@expl:breaks outerBreak]", "[@expl:continues outerContinue]", "(raise Break)", "(raise Continue)", "with Continue -> () end;")
}

func TestStatementContractReturnValues(t *testing.T) {
	got, diags := translateSource(t, `package p
func pair() (int, int) { return 2, 1 }
func swap() (x, y int) {
    /*@ returns x == 2 && y == 1 && \result_0 == x && \result_1 == y; */
    return pair()
}
func bare() (x int) {
    /*@ returns \result == 3; */
    { x = 3; return }
}
func empty() {
    /*@ returns \true; */ return
}
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	assertContains(t, got, "let (r2, r3) = (pair ()) in", "x <- r2;", "y <- r3;",
		"[@expl:returns] ((((x = 2) /\\ (y = 1)) /\\ (r2 = x)) /\\ (r3 = y))",
		"(return (r2, r3));", "[@expl:returns] (x = 3)", "[@expl:returns] true", "(return ());")
}

func TestStatementContractOldAndBehavior(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@ behavior positive: assumes n > 0; ensures \result == n + 1; */
func f(n int) int {
    /*@
    behavior positive:
        assumes n > 0;
        returns \result == \old(n) + 1;
    */
    { n++; return n }
}
`)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	assertContains(t, got,
		"ensures { [@expl:ensures behavior positive] ((old ((n > 0))) -> (result = (n + 1))) }",
		"label Stmt1 in",
		"[@expl:returns] ((((n1 > 0)) at Stmt1) -> (r2 = ((n1 at Stmt1) + 1)))")
}

func TestStatementContractProofs(t *testing.T) {
	const src = `package p
func validBreak() {
    for { /*@ breaks \true; */ break }
}
func internalBreak() {
    /*@ breaks \false; ensures \true; */
    for { break }
}
func invalidBreak() {
    for { /*@ breaks \false; */ break }
}
func validContinue(n int) {
    for i := 0; i < n; i++ { /*@ continues i < n; */ continue }
}
func invalidContinue(n int) {
    for i := 0; i < n; i++ { /*@ continues \false; */ continue }
}
func validReturn(n int) int {
    /*@ behavior positive: assumes n > 0; returns \result == \old(n) + 1; */
    { n++; return n }
}
func invalidReturn() int {
    /*@ returns \result == 2; */ return 1
}
func invalidCapture() int {
    /*@ returns \exists integer r2; r2 == 42 && \result == 42; */ return 0
}
func invalidSwitch(x int) int {
    switch x /*@ returns \false; */ { case 1: return 1 }
    return 0
}
func invalidNormal() int {
    x := 0
    /*@ ensures x == 0; */ x++
    return x
}
func validUnusedExit(x int) int {
    /*@ breaks \false; continues \false; returns \result == 42; ensures x == \old(x)+1; */ x++
    return 0
}
`
	want := map[string]bool{
		"validBreak'vc": true, "internalBreak'vc": true,
		"validContinue'vc": true, "validReturn'vc": true,
		"invalidBreak'vc": false, "invalidContinue'vc": false, "invalidReturn'vc": false,
		"invalidCapture'vc": false, "invalidSwitch'vc": false, "invalidNormal'vc": false,
		"validUnusedExit'vc": true,
	}
	checkContractProofs(t, src, want)
}

func checkContractProofs(t *testing.T, src string, want map[string]bool) {
	t.Helper()
	if _, err := exec.LookPath("why3"); err != nil {
		t.Skip("why3 not installed")
	}
	if _, err := exec.LookPath("z3"); err != nil {
		t.Skip("z3 not installed")
	}
	configured, err := exec.Command("why3", "config", "list-provers").Output()
	if err != nil || !strings.Contains(strings.ToLower(string(configured)), "z3") {
		t.Skip("z3 not configured in Why3")
	}
	got, diags := translateSource(t, src)
	if len(diags) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	path := filepath.Join(t.TempDir(), "contracts.mlw")
	if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := NewWhyMLPlugin().prover
	cfg.Provers = []string{"z3"}
	cfg.NoSplit = true
	goals, err := Prove(t.Context(), cfg, path)
	if err != nil {
		t.Fatalf("proof failed: %v\n%s", err, got)
	}
	for _, goal := range goals {
		name := goal.Goal
		answer := goal.Answers["z3"]
		proved, exists := want[name]
		if !exists || (answer == "Valid") != proved {
			t.Errorf("unexpected proof result: %s (%s)", name, answer)
		}
		if exists && !proved {
			words := strings.FieldsFunc(answer, func(r rune) bool { return !unicode.IsLetter(r) })
			if answer != "Invalid" && !slices.Contains(words, "sat") {
				t.Errorf("expected satisfiable negation of %s, got %s", name, answer)
			}
		}
		t.Logf("%s: %s (%.6fs)", name, answer, goal.Times["z3"])
		delete(want, name)
	}
	if len(want) != 0 {
		t.Errorf("missing goals: %v", want)
	}
}
