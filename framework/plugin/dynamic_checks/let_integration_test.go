package dynamicchecks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLetGeneratesTypedFunctions(t *testing.T) {
	const src = `package main
func main() {
	/*@ assert \let n = 2; n == 2; */
	/*@ assert (\let n = 2; n + 1) == 3; */
	return
}
`
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "input.go"))
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := runDynamicChecksPlugin(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func() bool", "func() int {", "n := 2", "return n == 2", "return n + 1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated code does not contain %q:\n%s", want, got)
		}
	}
}

func TestLetBindings(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

var calls int

func next(x int) int { calls++; return x }

/*@ requires (\let n = x; n + 1) == x + 1;
    requires (\let n = a[0]; n + 1) > 0;
    ensures \let i = 0; \old(a[i]) == a[i];
    ensures \let n = \old(x); n == \result; */
func check(x int64, a []int) int64 { return x }

/*@ ensures \let i = 0; \old(a[i]) == 1.25 && \result != i; */
func indexed(a []float64) (i int64) { return 1 }

func main() {
	/*@ assert \let n = 2; n == 2; */
	/*@ assert (\let n = 2; n + 1) == 3; */
	/*@ assert \let ok = 2 < 3; ok; */
	/*@ assert \let n = 2; \let n = n + 1; n == 3; */
	/*@ assert \let n = 2; \let n = 3; n == 3; */
	/*@ assert \let n = next(2); n > 0 && n < 3; */
	if calls != 1 { panic("initializer must run once") }
	check(2, []int{1})
	indexed([]float64{1.25})
	x := 2
	{
		x := int64(4)
		/*@ assert (\let n = x; n + 1) > x; */
		_ = x
	}
	/*@ assert (\let n = x; n + 1) > 2; */
	_ = x
}
`)
	if err != nil {
		t.Fatalf("running generated checks: %v\n%s", err, output)
	}
}

func TestLetViolations(t *testing.T) {
	tests := []struct{ name, kind, src string }{
		{"false assertion", "assertion", `package main
func main() {
	/*@ assert \let n = 2; n == 3; */
	return
}`},
		{"named result", "postcondition", `package main
/*@ ensures \let r = 0; \result == r; */
func f() (r int) { return 1 }
func main() { f() }`},
		{"snapshot index and named result", "postcondition", `package main
/*@ ensures \let i = 0; \old(a[i]) == a[i] && \result > i; */
func f(a []int) (i int) { a[0]++; return 1 }
func main() { f([]int{1, 2}) }`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := runInstrumentedProgram(t, tt.src)
			if err == nil || !strings.Contains(output, "panic: check failed at ") ||
				!strings.Contains(output, ": "+tt.kind) {
				t.Fatalf("expected %s failure, got %v\n%s", tt.kind, err, output)
			}
		})
	}
}
