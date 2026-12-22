package whyml

import (
	"strings"
	"testing"
)

func TestMapOperations(t *testing.T) {
	got, diags := translateSource(t, `package p
type Scores map[string]int
/*@ requires m != nil;
    ensures !has(m, k) && m[k] == 0;
    ensures \result == \old(m[k]) + 3; */
func take(m Scores, k string) int {
	alias := m
	alias[k] += 3
	value, ok := m[k]
	if !ok { panic("missing value") }
	delete(alias, k)
	return value
}
func read(k bool) string {
	var m map[bool]string
	var v string
	var ok bool
	v, ok = m[k]
	if nil == m && !ok { return v }
	return m[k]
}
func reset() int {
	m := map[int]bool{1: false, 2: true}
	clear(m)
	return len(m)
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got,
		"(GoMap.t (Bytes.seq go_octet) int)", "(not (GoMap.is_nil m))",
		"(not (GoMap.has m k))", "(old (GoMap.get m k 0))",
		"let alias_ = m in", "(GoMap.put alias_ k ((GoMap.get alias_ k 0) + 3))",
		"(GoMap.lookup m k 0)", "(GoMap.remove alias_ k)",
		"GoMap.create true 0 : (GoMap.t bool (Bytes.seq go_octet))",
		"(GoMap.lookup m k (Bytes.empty : Bytes.seq go_octet))",
		"(GoMap.get m k (Bytes.empty : Bytes.seq go_octet))",
		"(GoMap.put lit1 1 false)", "(GoMap.put lit1 2 true)",
		"(GoMap.clear m)", "(GoMap.length m)")
}

func TestMapIndexEvaluationOrder(t *testing.T) {
	got, diags := translateSource(t, `package p
func table() map[int]int { return make(map[int]int) }
func key() int { return 1 }
func value() int { return 2 }
func update() { table()[key()] += value() }
func swapKeys(m map[int]int, i, j int) { m[i], m[j] = m[j], m[i] }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "let base1 = (table ()) in", "let l2 = (key ()) in",
		"let o3 = (GoMap.get base1 l2 0) in let o4 = (value ()) in",
		"let r5 = (GoMap.get m j 0) in", "let r6 = (GoMap.get m i 0) in",
		"(GoMap.put m1 l2 r5);", "(GoMap.put m3 l4 r6);")
	for _, call := range []string{"(table ())", "(key ())", "(value ())"} {
		if strings.Count(got, call) != 1 {
			t.Errorf("expected exactly one evaluation of %s:\n%s", call, got)
		}
	}
}

func TestMapRange(t *testing.T) {
	got, diags := translateSource(t, `package p
func sum(m map[string]int) int {
	total := 0
	for _, v := range m { total += v }
	for k := range m { total -= m[k] }
	return total
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "GoMap.keys rng2", "GoMap.Keys.length keys3",
		"let v = (GoMap.get rng2 (GoMap.Keys.get keys3 i4) 0)",
		"let k = (GoMap.Keys.get keys7 i8)", "(GoMap.get m k 0)")
}

func TestMapDiagnostics(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"func f(m map[int][]int) {}", "map keys and values"},
		{"func f(m map[float64]int) {}", "map keys and values"},
		{"func f(m map[int]map[int]int) {}", "map keys and values"},
		{"func f(m map[int]int) { a := m; for k := range m { delete(a, k) } }", "mutation"},
		{"func f(m map[int]int) { for k := range m { m[k]++ } }", "mutation"},
		{"/*@ requires m[0] == 1; */\nfunc f(m map[string]int) {}", "expected map key of type string"},
		{"/*@ requires has(m, 1); */\nfunc f(m []int) {}", "map expected"},
	} {
		_, diags := translateSource(t, "package p\n"+tc.source)
		if len(diags) != 1 || diags[0].Warning || diags[0].Pos.Line != 2 || !strings.Contains(diags[0].Message, tc.want) {
			t.Errorf("%s: expected error containing %q on line 2, got %+v", tc.source, tc.want, diags)
		}
	}
}

func TestMapParameterAliasing(t *testing.T) {
	_, diags := translateSource(t, `package p
func read(a, b map[int]int) int { return a[0] + b[0] }
func write(a, b map[int]int) { alias := a; alias[1] = b[2] }
`)
	if len(diags) != 1 || !diags[0].Warning || diags[0].Pos.Line != 3 ||
		!strings.Contains(diags[0].Message, "distinct maps") {
		t.Fatalf("expected a separation warning for write, got %+v", diags)
	}
}

func TestMapNilContexts(t *testing.T) {
	got, diags := translateSource(t, `package p
type Table map[int]bool
/*@ ensures \result == \null; */
func empty() Table { return nil }
func size(m Table) int { return len(m) }
func check() int {
	var m Table = nil
	if m == nil { m = make(Table) }
	m[1] = false
	m = nil
	return size(nil) + len(m)
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	const nilMap = "(GoMap.create true 0 : (GoMap.t int bool))"
	assertContains(t, got, "(GoMap.is_nil result)", "(return "+nilMap+")",
		"let ref m = "+nilMap, "m <- "+nilMap, "(size "+nilMap+")")
}
