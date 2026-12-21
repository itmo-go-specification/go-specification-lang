package dynamicchecks_test

import (
	"strings"
	"testing"
)

func TestMemoryPreconditions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@
requires \valid(p);
requires \valid_read(q);
requires \initialized(p);
requires \separated(p, q);
requires r == \null;
requires \length(a) == 2;
*/
func check(p, q, r *int, a []int) {}

func main() {
	var zero int
	n := 7
	check(&zero, &n, nil, []int{1, 2})
}
`)
	if err != nil {
		t.Fatalf("valid memory preconditions failed: %v\n%s", err, output)
	}
}

func TestMemoryPredicatesInAssertions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

func check(p *int, a []int) {
	/*@ assert !\valid(p) && !\valid_read(p) && !\initialized(p); */
	/*@ assert !\valid(\null); */
	/*@ assert \null == \null; */
	/*@ assert !(\null != \null); */
	/*@ assert \length(a) == 0; */
	return
}

func main() { check(nil, nil) }
`)
	if err != nil {
		t.Fatalf("unexpected result for nil arguments: %v\n%s", err, output)
	}
}

func TestMemoryPostconditions(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@
ensures \length{Pre}(a) == 2;
ensures \length(\result) == 1;
ensures \valid(\result[0]);
*/
func first(a []*int) []*int {
	a = a[:1]
	return a
}

func main() { first([]*int{new(int), nil}) }
`)
	if err != nil {
		t.Fatalf("unexpected result for memory postconditions: %v\n%s", err, output)
	}
}

func TestQuantifiedMemoryPredicatesUseEntryValues(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@
ensures \forall i integer; 0 <= i < n ==> \valid{Pre}(a[i]);
ensures \forall i integer; 0 <= i < n ==> \old(\valid_read(a[i]));
ensures \forall i integer; 0 <= i < n ==> \initialized{Pre}(a[i]);
ensures \forall i integer; 0 <= i < n ==> \length{Pre}(b[i]) == 1;
*/
func clearEntries(a []*int, b [][]int, n int) {
	a[0] = nil
	b[0] = nil
}

func main() { clearEntries([]*int{new(int)}, [][]int{{1}}, 1) }
`)
	if err != nil {
		t.Fatalf("expected snapshots from before the assignments: %v\n%s", err, output)
	}
}

func TestSeparatedPreconditionRejectsAliasing(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

/*@ requires \separated(p, q, r); */
func check(p, q, r *int) {}

func main() {
	a, b := 1, 2
	check(&a, &b, &b)
}
`)
	if err == nil || !strings.Contains(output, "precondition") {
		t.Fatalf("expected a precondition failure for aliasing: %v\n%s", err, output)
	}
}

func TestSeparatedInLogicOnlyFile(t *testing.T) {
	output, err := runInstrumentedProgram(t, `package main

type Pointer = *int
/*@ predicate apart(p, q Pointer) = \separated(p, q); */
func main() {
	n := 42
	if apart(&n, &n) { panic("expected aliasing") }
}
`)
	if err != nil {
		t.Fatalf("logic-only file failed: %v\n%s", err, output)
	}
}
