package whyml

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gpma/framework/data"
	"gpma/framework/gosl/bind"
	"gpma/framework/gosl/front"
	"gpma/framework/parser"
)

// translateSource runs the parsing, binding and translation pipeline on a
// Go source and returns the WhyML module without location attributes.
func translateSource(t *testing.T, src string) (string, []Diagnostic) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir) // the annotation parser writes debug files to the cwd
	path := filepath.Join(dir, "input.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	astData := parseAndBind(t, path)
	res, err := Translate(astData, Options{SourcePath: "input.go"})
	if err != nil {
		t.Fatal(err)
	}
	return locAttr.ReplaceAllString(res.Module, ""), res.Diagnostics
}

var locAttr = regexp.MustCompile(`\[#"[^"]*" \d+ \d+ \d+ \d+\] `)

func parseAndBind(t *testing.T, path string) *data.ASTData {
	t.Helper()
	astData, err := parser.NewParser().ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	blocks := front.CollectRawBlocks(astData.FileSet, astData.File, path)
	spec, _ := front.BuildSpecModule(blocks)
	astData, err = bind.Bind(astData, spec)
	if err != nil {
		t.Fatal(err)
	}
	return astData
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("output does not contain %q:\n%s", w, got)
		}
	}
}

func TestFloat32Operations(t *testing.T) {
	got, diags := translateSource(t, `package p
type Single float32
const limit = 0.1
/*@ requires limit <= value && value < 1.0;
    ensures \result == (value + 1) / 2; */
func half(value Single) Single {
    value++
    value /= 2
    return value
}
func update(values []Single) {
    values[0]--
    values[0] *= -0.5
}
func compare(left, right Single) bool {
    return left == right || left != right || left > right || left >= right
}
func zero() Single { var value Single; return -value }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "use ieee_float.Float32 as F32", "value: F32.t",
		"(F32.le (0x1.99999ap-04:F32.t) value)", "(F32.lt value (0x1p+00:F32.t))",
		"(F32.div F32.RNE (F32.add F32.RNE value (0x1p+00:F32.t)) (0x1p+01:F32.t))",
		"F32.sub F32.RNE (values[0])", "F32.mul F32.RNE (values[0])",
		"(not (F32.eq left right))", "(F32.gt left right)", "(F32.ge left right)",
		"F32.zeroF", "(F32.neg value)")
	if strings.Contains(got, "F64") {
		t.Errorf("unexpected float64 operations:\n%s", got)
	}
}

func TestFloatConversions(t *testing.T) {
	got, diags := translateSource(t, `package p
/*@ ensures \result == float64(value); */
func widen(value float32) float64 { return float64(value) }
/*@ ensures \result == float32(value); */
func narrow(value float64) float32 { return float32(value) }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "use ieee_float.FloatConverter as FC",
		"(F64.eq result (go_float64 value))", "(return (go_float64 value))",
		"(F32.eq result (go_float32 value))", "(return (go_float32 value))")
}

func TestMixedFloatContract(t *testing.T) {
	_, diags := translateSource(t, `package p
/*@ requires left < right; */
func mixed(left float32, right float64) {}
`)
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "explicit conversion") {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
}

func TestFloat64Comparisons(t *testing.T) {
	for op, want := range map[string]string{
		"==": "(F64.eq left right)", "!=": "(not (F64.eq left right))",
		"<": "(F64.lt left right)", "<=": "(F64.le left right)",
		">": "(F64.gt left right)", ">=": "(F64.ge left right)",
	} {
		t.Run(op, func(t *testing.T) {
			got, diags := translateSource(t, `package p
type Double float64
/*@ ensures \result <==> (left `+op+` right); */
func compare(left, right Double) bool { return left `+op+` right }
`)
			if len(diags) != 0 {
				t.Fatal(diags)
			}
			assertContains(t, got, "use ieee_float.Float64 as F64", "left: F64.t",
				"-> "+want, "(return "+want+")")
		})
	}
}

func TestFloat64Arithmetic(t *testing.T) {
	for op, fn := range map[string]string{"+": "add", "-": "sub", "*": "mul", "/": "div"} {
		t.Run(op, func(t *testing.T) {
			got, diags := translateSource(t, `package p
type Double float64
/*@ requires left `+op+` right >= 0;
    ensures \result == left `+op+` right; */
func calculate(left, right Double) Double {
    value := left `+op+` right
    /*@ assert value == left `+op+` right; */
    return value
}
func update(values []Double, right Double) { values[0] `+op+`= right }
`)
			if len(diags) != 0 {
				t.Fatal(diags)
			}
			app := "(F64." + fn + " F64.RNE "
			if strings.Count(got, app+"left right)") != 4 {
				t.Errorf("expected arithmetic in requires, ensures, assert and body:\n%s", got)
			}
			assertContains(t, got, app+"(values[0]) right)")
		})
	}
}

func TestFloat64Updates(t *testing.T) {
	got, diags := translateSource(t, `package p
func update(initial float64) float64 {
    value := initial
    value += 2
    value -= 0.5
    value *= 3
    value /= 4
    value++
    value--
    return value
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "F64.add F64.RNE value (0x1p+01:F64.t)", "F64.sub F64.RNE value (0x1p-01:F64.t)",
		"F64.mul F64.RNE value (0x1.8p+01:F64.t)", "F64.div F64.RNE value (0x1p+02:F64.t)",
		"F64.add F64.RNE value (0x1p+00:F64.t)", "F64.sub F64.RNE value (0x1p+00:F64.t)")
}

func TestFloat64Constants(t *testing.T) {
	got, diags := translateSource(t, `package p
const limit = 0.1
/*@ requires -1 <= value && value < 1.5;
    ensures \result <==> (value > 0 && value <= limit); */
func within(value float64) bool {
    var zero float64
    return value > zero && value <= 0.1
}
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got, "(F64.le (F64.neg (0x1p+00:F64.t)) value)",
		"(F64.lt value (0x1.8p+00:F64.t))",
		"(F64.gt value F64.zeroF)", "(F64.le value (0x1.999999999999ap-04:F64.t))")
}

func TestStringComparisons(t *testing.T) {
	got, diags := translateSource(t, `package p
const word = "\xc3\xa9"
/*@ requires left != "";
    ensures \result <==> (left == right && left != word);
*/
func same(left, right string) bool { return left == right && left != word }
/*@ ensures \result == 2; */
func size() int { value := word; return len(value) }
func empty() string { var value string; return value }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got,
		"(go_string_equal left right)", "(not (go_string_equal left",
		"(left = right)", "(left <> (Bytes.empty",
		"(Bytes.cons (195:go_octet) (Bytes.cons (169:go_octet)",
		"(Bytes.length value)",
	)
}

const stringOperations = `package p
/*@ ensures \result == left + right;
    ensures len(\result) == len(left) + len(right); */
func join(left, right string) string { left += right; return left }
/*@ requires 0 <= idx && idx < len(text);
    ensures \result == text[idx];
    ensures 0 <= \result && \result <= 255; */
func at(text string, idx int) byte { return text[idx] }
/*@ requires 0 <= lo && lo <= hi && hi <= len(text);
    ensures \result == text[lo:hi];
    ensures len(\result) == hi - lo; */
func part(text string, lo, hi int) string { return text[lo:hi] }
/*@ requires 0 <= split && split <= len(text);
    ensures \result == text[split:] + text[:split]; */
func rotate(text string, split int) string { return text[split:] + text[:split] }
/*@ ensures \result == text[:]; */
func full(text string) string { return text[:] }
/*@ ensures \result == 169; */
func octet() byte { text := "\xc3\xa9"; return text[1:][0] }
`

func TestStringOperations(t *testing.T) {
	got, diags := translateSource(t, stringOperations)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got,
		"requires { 0 <= idx < Bytes.length text }",
		"(Bytes.(++) left right)", "(go_byte_at text idx)",
		"(Bytes.([..]) text lo hi)", "(Bytes.([_..]) text split)",
		"(Bytes.([..]) text 0 split)", "(result = text)",
		"(go_byte_at (Bytes.([_..]) text 1) 0)",
	)
}

func TestProveStringOperations(t *testing.T) {
	if _, err := exec.LookPath("why3"); err != nil {
		t.Skip("why3 not installed")
	}
	got, diags := translateSource(t, stringOperations)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	mlw := filepath.Join(t.TempDir(), "strings.mlw")
	if err := os.WriteFile(mlw, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := NewWhyMLPlugin().prover
	cfg.Provers = []string{"z3"}
	goals, err := Prove(t.Context(), cfg, mlw)
	if err != nil {
		t.Fatal(err)
	}
	if len(goals) == 0 {
		t.Fatal("no verification conditions generated")
	}
	for _, goal := range goals {
		if !goal.Proved {
			t.Error(goal.String())
		}
	}
}

func TestStringSliceEvaluationOrder(t *testing.T) {
	got, diags := translateSource(t, `package p
func source() string { return "abc" }
func start() int { return 1 }
func stop() int { return 2 }
func bounded() string { return source()[start():stop()] }
func suffix() string { return source()[start():] }
`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, got,
		"let o1 = (source ()) in let o2 = (start ()) in let o3 = (stop ()) in",
		"let o1 = (source ()) in let o2 = (start ()) in (Bytes.([_..]) o1 o2)",
	)
}

func TestStringLengthOperators(t *testing.T) {
	for _, op := range []string{"<", ">", "<=", ">=", "==", "!="} {
		t.Run(op, func(t *testing.T) {
			comparison := "len(text) " + op + " len(data)"
			got, diags := translateSource(t, `package p
/*@ requires `+comparison+`; */
func check(text string, data []int) bool { return `+comparison+` }
`)
			if len(diags) != 0 {
				t.Fatal(diags)
			}
			if op == "!=" {
				assertContains(t, got,
					"(not ((Bytes.length text) = (length data)))",
					"((Bytes.length text) <> (length data))",
				)
			} else {
				want := "((Bytes.length text) " + strings.ReplaceAll(op, "==", "=") + " (length data))"
				if strings.Count(got, want) != 2 {
					t.Errorf("missing comparison %s in code or contract:\n%s", want, got)
				}
			}
		})
	}
}

func TestCallsEvaluatedLeftToRight(t *testing.T) {
	got, _ := translateSource(t, `package p
func f(x int) int { return x }
func g(x int) int { return f(x) - f(x+1) }
`)
	// Both operands are let-bound in Go order before the subtraction.
	assertContains(t, got, "(let o1 = (f x) in let o2 = (f (x + 1)) in (o1 - o2))")
}

func TestOperandsWithoutCallsAreNotBound(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(a []int, i int) int { return a[i] + i*2 }
`)
	assertContains(t, got, "(return ((a[i]) + (i * 2)))")
}

func TestContinueRunsPostStatement(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(n int) int {
	c := 0
	for i := 0; i < n; i++ {
		if i == 1 { continue }
		c++
	}
	return c
}
`)
	// The native WhyML continue would skip `i <- i + 1`.
	assertContains(t, got, "(raise Continue);", "with Continue -> () end;\n        i <- (i + 1);")
	if strings.Contains(got, "continue;") {
		t.Errorf("native continue used in a loop with a post statement:\n%s", got)
	}
}

func TestContinueWithoutPostStatement(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(n int) {
	for n > 0 {
		n--
		if n == 1 { continue }
	}
}
`)
	assertContains(t, got, "continue;")
}

func TestBreakInSwitchLeavesSwitch(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(n int) int {
	s := 0
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			break
		}
		s++
	}
	return s
}
`)
	assertContains(t, got, "(raise Break);", "with Break -> () end;")
	if strings.Contains(got, "break;") {
		t.Errorf("native break used inside a switch:\n%s", got)
	}
}

func TestLabeledBreakLeavesOuterLoop(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(n int) {
outer:
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if j == i { break outer }
		}
	}
}
`)
	assertContains(t, got, "(raise Break);", "with Break -> () end;")
}

func TestParallelAssignment(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(x, y int) (int, int) {
	x, y = y, x
	return x, y
}
`)
	// All right-hand sides are evaluated before any assignment.
	assertContains(t, got, "let r1 = y1 in", "let r2 = x1 in", "x1 <- r1;", "y1 <- r2;")
}

func TestIndexedAssignmentEvaluatesIndexFirst(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(a []int, i int) {
	i, a[i] = 1, 2
}
`)
	// a[i] uses the value of i before the assignment i = 1.
	assertContains(t, got, "let l1 = i1 in", "i1 <- r2;", "(a[l1] <- r3)")
}

func TestSwapUsesExchange(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(a []int, i, j int) { a[i], a[j] = a[j], a[i] }
`)
	assertContains(t, got, "(swap a i j);")
}

func TestMutableParameter(t *testing.T) {
	got, _ := translateSource(t, `package p
/*@ requires n >= 0; ensures \result == \old(n); */
func g(n int) int {
	m := n
	for n > 0 { n-- }
	return m
}
`)
	// The parameter is copied to a local ref; contracts refer to the
	// caller's value.
	assertContains(t, got, "let g (n: int) : int", "requires { [@expl:requires] (n >= 0) }", "let ref n1 = n in", "(result = (old n))")
}

func TestDivisionIsComputerDivision(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(a, b int) int { return a/b + a%b }
`)
	assertContains(t, got, "use mach.int.Int", "((a / b) + (a % b))")
}

func TestNamedResultsAndBareReturn(t *testing.T) {
	got, _ := translateSource(t, `package p
/*@ ensures q * 2 + r == x; */
func g(x int) (q, r int) {
	q = x / 2
	r = x % 2
	return
}
`)
	assertContains(t, got, "let ref q = 0 in", "let ref r = 0 in", "(return (q, r));",
		"returns { (result0, result1) -> [@expl:ensures] (((result0 * 2) + result1) = x) }")
}

func TestPanicIsUnreachable(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(x int) int {
	if x < 0 { panic("negative") }
	return x
}
`)
	assertContains(t, got, "[@expl:unreachable panic] absurd")
}

func TestLoopWithoutVariantDiverges(t *testing.T) {
	got, _ := translateSource(t, `package p
func g(n int) {
	for n != 0 { n-- }
}
func h(n int) { g(n) }
`)
	assertContains(t, got, "let g (n: int) : unit\n    diverges", "let h (n: int) : unit\n    diverges")
}

func TestRecursion(t *testing.T) {
	got, _ := translateSource(t, `package p
func even(n int) bool { if n == 0 { return true }; return odd(n - 1) }
func odd(n int) bool { if n == 0 { return false }; return even(n - 1) }
`)
	assertContains(t, got, "let rec even (n: int) : bool", "with odd (n: int) : bool")
}

func TestRangeLoop(t *testing.T) {
	got, _ := translateSource(t, `package p
func sum(a []int) int {
	s := 0
	for _, v := range a { s += v }
	return s
}
`)
	assertContains(t, got, "let n1 = length a in", "invariant { [@expl:range index] 0 <= i2 <= n1 }",
		"variant { n1 - i2 }", "let v = a[i2] in", "i2 <- i2 + 1;")
}

func TestUnsupportedIsReported(t *testing.T) {
	got, diags := translateSource(t, `package p
func g(x int) int { return x << 1 }
func h(x int) int { return x }
`)
	if len(diags) != 1 || !strings.Contains(diags[0].Message, "operator << is not supported") {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
	assertContains(t, got, "(* g: not translated:", "let h (x: int) : int")
}

func TestOrderWarning(t *testing.T) {
	_, diags := translateSource(t, `package p
func f(a []int) int { a[0] = 1; return 0 }
func g(a []int) int { return a[0] + f(a) }
`)
	if len(diags) != 1 || !diags[0].Warning || !strings.Contains(diags[0].Message, "does not specify whether a[0] is read") {
		t.Fatalf("unexpected diagnostics: %+v", diags)
	}
}

// TestWhyMLDemos proves the demo programs when why3 is installed (the
// development container provides it with Z3 and CVC5).
func TestWhyMLDemos(t *testing.T) {
	if _, err := exec.LookPath("why3"); err != nil {
		t.Skip("why3 not installed")
	}
	demo, _ := filepath.Abs("../../../whyml-demo")
	cases := []struct {
		file      string
		unproved  int
		wantLines []string
	}{
		{"sort/insertion_sort.go", 0, nil},
		{"success/control_flow.go", 0, nil},
		{"success/strings.go", 0, nil},
		{"success/float32.go", 0, nil},
		{"success/float64.go", 0, nil},
		{"behaviors/behaviors.go", 2, []string{"45:", "67:"}},
		{"failure/failures.go", 9, []string{"13:", "36:", "47:", "55:", "61:", "67:", "90:", "106:"}},
		{"failure/float32.go", 2, []string{"5:", "14:"}},
		{"failure/float64.go", 3, []string{"4:", "11:", "19:"}},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			src := filepath.Join(demo, tc.file)
			dir := t.TempDir()
			t.Chdir(dir)
			astData := parseAndBind(t, src)
			res, err := Translate(astData, Options{SourcePath: src})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range res.Diagnostics {
				t.Errorf("diagnostic: %s: %s", d.Pos, d.Message)
			}
			mlw := filepath.Join(dir, "out.mlw")
			if err := os.WriteFile(mlw, []byte(res.Module), 0o644); err != nil {
				t.Fatal(err)
			}
			cfg := NewWhyMLPlugin().prover
			cfg.Timeout = 5
			goals, err := Prove(t.Context(), cfg, mlw)
			if err != nil {
				t.Fatal(err)
			}
			var failed []string
			for _, g := range goals {
				if !g.Proved {
					failed = append(failed, g.String())
				}
			}
			if len(failed) != tc.unproved {
				t.Errorf("%d unproved goals, want %d:\n%s", len(failed), tc.unproved, strings.Join(failed, "\n"))
			}
			all := strings.Join(failed, "\n")
			for _, l := range tc.wantLines {
				if !strings.Contains(all, ":"+l) {
					t.Errorf("no unproved goal at line %s:\n%s", l, all)
				}
			}
		})
	}
}

// TestDemoModulesUpToDate checks that the generated WhyML committed next to
// the demo sources matches the translator. Regenerate with:
//
//	./build/framework file --plugin whyml ../whyml-demo/sort/insertion_sort.go
func TestDemoModulesUpToDate(t *testing.T) {
	demo, _ := filepath.Abs("../../../whyml-demo")
	for _, name := range []string{
		"sort/insertion_sort", "success/control_flow", "success/strings", "success/float32", "success/float64",
		"behaviors/behaviors", "failure/failures", "failure/float32", "failure/float64",
	} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join(demo, name+".go")
			want, err := os.ReadFile(filepath.Join(demo, name+".mlw"))
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(t.TempDir())
			res, err := Translate(parseAndBind(t, src), Options{SourcePath: filepath.Base(src)})
			if err != nil {
				t.Fatal(err)
			}
			if res.Module != string(want) {
				t.Errorf("%s.mlw is out of date; regenerate it with the whyml plugin", name)
			}
		})
	}
}
