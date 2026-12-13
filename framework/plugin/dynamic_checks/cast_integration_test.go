package dynamicchecks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCastPrecondition(t *testing.T) {
	const source = `package main
/*@ requires ((int)x) == 2; */
func check(x float64) {}
func main() { check(2.75) }
`
	path := filepath.Join(t.TempDir(), "input.go")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := runDynamicChecksPlugin(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "checks.CheckAt(int(x) == 2,") {
		t.Fatalf("expected a Go conversion in the precondition:\n%s", got)
	}
}

func TestCastExpressions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

type Count int

/*@
requires ((int)x) == 2;
requires ((Count)(x + 1)) == 3;
ensures (int)\result == (integer)\old(x) + 1;
*/
func next(x float64) float64 {
	/*@ assert (float64)(int32)x == 2; */
	/*@ assert (x) - 1 == 1.75; */
	return x + 1
}

func main() { next(2.75) }
`)
	if err != nil {
		t.Fatalf("casts in contracts and assertions failed: %v\n%s", err, output)
	}
}

func TestCastOldIndexedValueInQuantifier(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main
/*@ ensures \forall i integer; 0 <= i < len(a) ==> \old((int)a[i]) == 1; */
func clearFirst(a []float64) { a[0] = 0 }
func main() { clearFirst([]float64{1.25, 1.75}) }
`)
	if err != nil {
		t.Fatalf("expected cast of the original elements inside the loop: %v\n%s", err, output)
	}
}

func TestCastRejectsWrongValue(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main
/*@ requires ((int)x) == 2; */
func check(x float64) {}
func main() { check(3.1) }
`)
	if err == nil || !strings.Contains(output, "precondition") {
		t.Fatalf("expected failed precondition: %v\n%s", err, output)
	}
}
