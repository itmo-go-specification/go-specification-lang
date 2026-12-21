package dynamicchecks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiVariableQuantifiers(t *testing.T) {
	tests := []struct {
		name string
		spec string
		want []string
	}{
		{
			name: "forall",
			spec: `\forall i, j integer; (((0 <= i) && (i < 2)) && ((0 <= j) && (j < 2))) ==> ((i + j) >= 0)`,
			want: []string{"for i := 0; i < 2", "for j := 0; j < 2", "if !(i+j >= 0)", "return false"},
		},
		{
			name: "exists with reordered bounds and three indices",
			spec: `\exists i, j, k integer; 0 <= k < 2 && 1 <= j < 3 && i + j == k && 0 <= i < 4`,
			want: []string{"for i := 0; i < 4", "for j := 1; j < 3", "for k := 0; k < 2", "if i+j == k", "return true"},
		},
		{
			name: "forall retains extra guard",
			spec: `\forall i, j integer; i < j && 0 <= i < 3 && 0 <= j < 3 ==> i != j`,
			want: []string{"!(i < j) || i != j"},
		},
		{
			name: "exists with inclusive bounds only",
			spec: `\exists i, j integer; 0 <= i <= 2 && i <= j <= 3`,
			want: []string{"for j := i; j <= 3", "if j == 3", "if i == 2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "package example\nfunc check() {\n/*@ assert " + tt.spec + "; */\nreturn\n}\n"
			path := filepath.Join(t.TempDir(), "input.go")
			if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := runDynamicChecksPlugin(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, fragment := range tt.want {
				if !strings.Contains(got, fragment) {
					t.Fatalf("missing %q in:\n%s", fragment, got)
				}
			}
		})
	}
}

func TestQuantifierDependentTypedBounds(t *testing.T) {
	src := `package example

/*@ requires \forall i, j integer; 0 <= i < j && 0 <= j < n ==> i != j; */
func check(n int64) {}
`
	path := filepath.Join(t.TempDir(), "input.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := runDynamicChecksPlugin(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"for j := int64(0); j < n", "for i := int64(0); i < j"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("missing %q in:\n%s", fragment, got)
		}
	}
}

func TestMultiVariableQuantifierResults(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@
requires \forall i, j integer; 0 <= i < j && 0 <= j < n ==> i != j;
requires \exists i, j integer; 0 <= i < n && i <= j < n && i + j == 4;
requires \forall i, j integer; 0 <= i < n && 0 <= j < 3 ==> i + j >= 0;
requires \exists i, j integer; 0 <= i < 3 && 0 <= j < n && i + j == 4;
requires \exists i, j, k integer; 0 <= i < 3 && 0 <= j < 3 && 0 <= k < n && i + j == 1 && j + k == 2;
requires \forall i, j integer; 0 <= i < n && 0 <= j < 0 ==> \false;
requires !(\exists i, j integer; 0 <= i < 0 && 0 <= j < n && \true);
*/
func check(n int64) {}

func main() { check(3) }
`)
	if err != nil {
		t.Fatalf("unexpected quantifier result: %v\n%s", err, output)
	}
}

func TestQuantifierLetBoundScope(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ requires \forall i, j integer; 0 <= i < (\let j = j + 1; j) && 0 <= j < n ==> i <= j; */
func check(n int) {}

func main() {
	check(3)
	/*@ assert \forall i integer; 0 <= i < (\let i = 3; i) ==> i < 3; */
	return
}
`)
	if err != nil {
		t.Fatalf("unexpected quantifier result: %v\n%s", err, output)
	}
}

func TestQuantifierShiftBoundType(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@
requires \forall i integer; 0 <= i < n ==> (\exists j integer; 0 <= j < (1 << i) && j == 0);
requires \forall i integer; 0 <= i < n ==> (\exists j integer; 0 <= j < (256 >> i) && j == 0);
*/
func check(n uint8) {}

func main() { check(9) }
`)
	if err != nil {
		t.Fatalf("unexpected quantifier result: %v\n%s", err, output)
	}
}

func TestQuantifierDoesNotHideNamedResult(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures \forall i, j integer; 0 <= i < 1 && 0 <= j < 1 ==> \result == i; */
func f() (i int) { return 1 }

func main() { f() }
`)
	if err == nil || !strings.Contains(output, "postcondition") {
		t.Fatalf("expected failed postcondition, got %v\n%s", err, output)
	}
}

func TestQuantifierRenamesIndexInBoundsAndSnapshot(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ ensures \exists i, j integer; 0 <= i < 1 && i <= j < 1 && \old(a[i]) == \result && j == i; */
func f(a []int) (i int) { a[0] = 0; return 7 }

func main() { f([]int{7}) }
`)
	if err != nil {
		t.Fatalf("expected a witness at i = j = 0, got %v\n%s", err, output)
	}
}
