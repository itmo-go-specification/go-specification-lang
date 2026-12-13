package dynamicchecks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBitwiseAssertions(t *testing.T) {
	const src = `package main
func main() {
	/*@ assert 1 << 2 == 4; */
	/*@ assert 8 >> 2 == 2; */
	/*@ assert 6 & 3 == 2; */
	/*@ assert 4 | 3 == 7; */
	/*@ assert 6 ^ 3 == 5; */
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
	compact := strings.Join(strings.Fields(got), "")
	for _, expr := range []string{"(1<<2)==4", "(8>>2)==2", "(6&3)==2", "(4|3)==7", "(6^3)==5"} {
		if !strings.Contains(compact, "checks.CheckAt("+expr+",") {
			t.Errorf("missing bitwise assertion %q in:\n%s", expr, got)
		}
	}
}

func TestBitwisePrecedence(t *testing.T) {
	// ACSL parses (x + 2) << 2 and x | (3 ^ 1).
	output, err := runInstrumentedProgram(t, `package main
/*@ requires x + 2 << 2 == 12 && x | 3 ^ 1 == 3; */
func check(x int) {}
func main() { check(1) }
`)
	if err != nil {
		t.Fatalf("bitwise precondition failed: %v\n%s", err, output)
	}
}
