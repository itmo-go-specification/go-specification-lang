package dynamicchecks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResultNamesAvoidCollisions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

type offset struct{ n int }

/*@ ensures \result_0 == __result_2 && \result_1 == __result_2 + __result_0.n; */
func (__result_0 offset) pair(__result_2 int) (int, int) {
	__result_1 := __result_0.n
	return __result_2, __result_2 + __result_1
}

func main() {
	if a, b := (offset{3}).pair(7); a != 7 || b != 10 {
		panic("unexpected return values")
	}
}
`)
	if err != nil {
		t.Fatalf("instrumented program failed: %v\n%s", err, output)
	}
}

func TestResultNameCollisionChecksReturnedValue(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures \result == __result_0; */
func increment(__result_0 int) int { return __result_0 + 1 }

func main() { increment(7) }
`)
	if err == nil || !strings.Contains(output, "check failed") || !strings.Contains(output, "postcondition") {
		t.Fatalf("expected a postcondition failure: %v\n%s", err, output)
	}
}

func TestMultiResultSwapAtRuntime(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main
/*@ ensures \true; */
func swap() (x, y int) { x, y = 1, 2; return y, x }
func main() {
	x, y := swap()
	if x != 2 || y != 1 {
		panic("return values changed")
	}
}
`)
	if err != nil {
		t.Fatalf("instrumented swap failed: %v\n%s", err, output)
	}
}

func TestMultiResultReturnsPreserveGoSemantics(t *testing.T) {
	src := `package example

/*@ ensures \result_0 == 2 && \result_1 == 1; */
func Swap() (a, b int) {
	a = 1
	b = 2
	return b, a
}

func pair() (int, int) { return 1, 2 }

/*@ ensures \result_0 == 1 && \result_1 == 2; */
func Pair() (a, b int) { return pair() }
`
	path := filepath.Join(t.TempDir(), "input.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := runDynamicChecksPlugin(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a, b = b, a", "a, b = pair()"} {
		if !strings.Contains(got, want) {
			t.Fatalf("generated code does not contain %q:\n%s", want, got)
		}
	}
}
