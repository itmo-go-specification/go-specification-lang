package whyml

import (
	"strings"
	"testing"
)

func TestExitContracts(t *testing.T) {
	got, diags := translateSource(t, `package p
import system "os"
//@ exits exact: \exit_status == exit_status;
//@ ensures \result == 0;
func stop(exit_status int) int {
	if exit_status != 0 { system.Exit(exit_status) }
	return 0
}
/*@ exits outer: \exit_status == n; */
func run(n int) int {
	/*@ exits block: \exit_status == n; */
	{
		/*@ exits inner: \exit_status == \old(n); */
		x := stop(n)
		return x
	}
}
func raw() { system.Exit(stop(0)) }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "exception GoExit int",
		"raises { GoExit exit_status1 -> [@expl:exits exact] (exit_status1 = exit_status) }",
		"ensures { [@expl:ensures] (result = 0) }",
		"raise (GoExit exit_status)", "[@expl:exits outer]",
		"let x = (try (stop n) with GoExit exit_status ->",
		"[@expl:exits block]", "[@expl:exits inner]", "(n at Stmt2)",
		"raise (GoExit exit_status) end) in", "raises { GoExit _ -> true }",
		"raise (GoExit (stop 0))")
	for _, fragment := range []string{"exception GoExit", "(stop n)", "(stop 0)"} {
		if strings.Count(got, fragment) != 1 {
			t.Errorf("expected exactly one %q in:\n%s", fragment, got)
		}
	}
}

func TestExitIsNotReturnOrPanic(t *testing.T) {
	got, diags := translateSource(t, `package os
func Exit(code int) {}
/*@ exits \false; ensures \result == n; */
func f(n int) int {
	/*@ exits \exit_status == 42; */ Exit(n)
	if n < 0 { panic("negative") }
	return n
}
`)
	if len(diags) != 0 || strings.Contains(got, "GoExit") {
		t.Fatalf("unexpected process exit: %+v\n%s", diags, got)
	}
	assertContains(t, got, "(exit n)", "[@expl:unreachable panic] absurd", "(return n)")
}

func TestExitStatusDiagnostics(t *testing.T) {
	for _, tc := range []struct{ contract, statement, want string }{
		{`requires \exit_status == 0;`, "", `\exit_status is only allowed`},
		{`ensures \exit_status == 0;`, "", `\exit_status is only allowed`},
		{`behavior b: assumes \exit_status == 1; exits \true;`, "", `\exit_status is only allowed`},
		{`exits \result == 0;`, "", `\result is only allowed`},
		{`exits ret == 0;`, "", `unknown identifier "ret"`},
		{`exits \old(\exit_status) == 1;`, "", `\exit_status has no value at entry`},
		{`exits \exit_status == \true;`, "", "cannot compare"},
		{"", `returns \exit_status == 0;`, `\exit_status is only allowed`},
		{"", `exits \result == 1;`, `\result is only allowed`},
		{"", `exits \old(\exit_status) == 0;`, `\exit_status has no value at entry`},
	} {
		t.Run(tc.contract+tc.statement, func(t *testing.T) {
			pre, stmt, line := "", "", 2
			if tc.contract != "" {
				pre = "/*@ " + tc.contract + " */"
			} else {
				stmt, line = "/*@ "+tc.statement+" */", 4
			}
			_, diags := translateSource(t, "package p\n"+pre+"\nfunc f() (ret int) {\n"+stmt+"\nreturn 1\n}")
			if len(diags) != 1 || diags[0].Warning || diags[0].Pos.Line != line || !strings.Contains(diags[0].Message, tc.want) {
				t.Fatalf("want %q at line %d, got %+v", tc.want, line, diags)
			}
		})
	}
}

func TestExitProofs(t *testing.T) {
	checkContractProofs(t, `package p
import "os"
/*@ ensures n == 0 && \result == 0;
    exits nonzero: \exit_status != 0;
    behavior bad: assumes n != 0; exits exact: \exit_status == n;
    behavior good: assumes n == 0; exits \false; */
func check(n int) int {
	if n != 0 { os.Exit(n) }
	return 0
}
/*@ ensures n == 0 && \result == 0; exits \exit_status == n; */
func relay(n int) int {
	/*@ exits \exit_status == n; */
	x := check(n)
	return x
}
/*@ ensures \false; exits \exit_status == 7; */
func nested() {
	/*@ exits \exit_status == 7; ensures \false; */
	os.Exit(relay(7))
}
/*@ requires len(a) > 0;
    behavior zero: assumes a[0] == 0; exits \exit_status == \old(a[0]) + 1; */
func update(a []int) {
	/*@ behavior zero: assumes a[0] == 0; exits \exit_status == \old(a[0]) + 1; */
	{ a[0] = 1; os.Exit(a[0]) }
}
/*@ exits \false; ensures \result == 1; */
func normal() int {
	/*@ exits \false; returns \result == 1; */
	return 1
}
/*@ exits \exit_status == 0; ensures \false; */
func zero() { os.Exit(0) }
`, map[string]bool{
		"check_'vc": true, "relay'vc": true, "nested'vc": true,
		"update'vc": true, "normal'vc": true, "zero'vc": true,
	})
}

func TestExitViolations(t *testing.T) {
	checkContractProofs(t, `package p
import . "os"
/*@ exits \exit_status == 1; exits \exit_status == 2; */
func wrongCode() { Exit(1) }
/*@ exits \false; */
func forbidden() { Exit(0) }
/*@ behavior active: assumes n == 0; exits \exit_status == 1; */
func wrongBehavior(n int) { if n == 0 { Exit(2) } }
/*@ exits \exit_status == 3; ensures \false; */
func stop() int { Exit(3); return 0 }
/*@ exits \exit_status == 4; */
func wrongCaller() int { return stop() }
func wrongStatement() {
	/*@ behavior active: assumes \true; exits \exit_status == 4; */
	{ /*@ exits \exit_status == 3; */ stop() }
}
/*@ exits \exists integer exit_status; exit_status == 7 && \exit_status == 7; */
func capture() { Exit(2) }
`, map[string]bool{
		"wrongCode'vc": false, "forbidden'vc": false, "wrongBehavior'vc": false,
		"stop'vc": true, "wrongCaller'vc": false, "wrongStatement'vc": false, "capture'vc": false,
	})
}
