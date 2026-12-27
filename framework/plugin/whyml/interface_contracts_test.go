package whyml

import (
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"gpma/framework/plugin/whyml/testdata/interfaces/negative"
	"gpma/framework/plugin/whyml/testdata/interfaces/positive"
)

func TestInterfaceInheritedContracts(t *testing.T) {
	cfg := NewWhyMLPlugin().prover
	cfg.NoSplit = true
	cfg.Expected = map[string]int{
		"boundedFirst_pick'vc": 1, "boundedSecond_pick'vc": 1,
		"boundedChoose'vc": 1, "direct'vc": 1,
	}
	for _, g := range proveInterfaceFixture(t, "positive/contracts.go", cfg) {
		if !g.Proved {
			t.Errorf("%s: expected Valid, got %v", g, g.Answers)
		}
	}
}

func TestInterfaceInheritedContractViolations(t *testing.T) {
	cfg := NewWhyMLPlugin().prover
	cfg.Expected = map[string]int{
		"wrongPicker_pick'vc": 1, "correctPicker_pick'vc": 1,
		"failsRequiredArgument'vc": 1,
	}
	want := map[string]int{"wrongPicker_pick'vc": 5, "failsRequiredArgument'vc": 18}
	for _, g := range proveInterfaceFixture(t, "negative/contracts.go", cfg) {
		if line, ok := want[g.Goal]; ok {
			if g.Proved || filepath.Base(g.File) != "contracts.go" || g.Line != line || g.Answers["z3"] != "Unknown (sat)" {
				t.Errorf("expected violation at line %d, got %s %v", line, g, g.Answers)
			}
			delete(want, g.Goal)
		} else if !g.Proved {
			t.Errorf("unexpected unresolved VC: %s %v", g, g.Answers)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing violations: %v", want)
	}
}

func TestInterfaceInheritedContractValues(t *testing.T) {
	for range 3 {
		for _, input := range []int{0, 1, 10} {
			for _, first := range []bool{false, true} {
				if got := positive.BoundedChoose(first, input); got != input {
					t.Errorf("BoundedChoose(%t, %d) = %d, want %d", first, input, got, input)
				}
			}
			if got := positive.Direct(input); got != input {
				t.Errorf("Direct(%d) = %d, want %d", input, got, input)
			}
		}
	}
	if got := negative.WrongPicker(0).Pick(0); got != -1 {
		t.Errorf("expected -1 from Pick(0) to contradict the inherited identity, got %d", got)
	}
	if got := negative.FailsRequiredArgument(); got != -1 {
		t.Errorf("expected the Go call to Pick(-1) to return -1, got %d", got)
	}
}

func TestInterfaceContractTranslation(t *testing.T) {
	src := interfaceSource(t, "positive/contracts.go")
	tr, err := Translate(src, Options{})
	if err != nil || len(tr.Diagnostics) != 0 {
		t.Fatalf("translation failed: %v %+v", err, tr)
	}
	module := locAttr.ReplaceAllString(tr.Module, "")
	first, rest, ok := strings.Cut(module, "let boundedSecond_pick ")
	if !ok {
		t.Fatal(module)
	}
	second, _, _ := strings.Cut(rest, "\n\n")
	assertContains(t, first, "[@expl:requires BoundedPicker.Pick nonnegative] (arg >= 0)",
		"[@expl:ensures BoundedPicker.Pick value] ((result = (old arg)) /\\ (result = result))")
	assertContains(t, second, "[@expl:requires BoundedPicker.Pick nonnegative] (n >= 0)",
		"[@expl:requires limit]", "[@expl:ensures own]", "[@expl:ensures NonpositivePicker.Pick result_bound]")
	if strings.Contains(first, "NonpositivePicker.Pick") {
		t.Fatal("inherited a contract from an interface the receiver does not implement")
	}
}

func TestInterfaceContractDiagnostics(t *testing.T) {
	for _, tc := range []struct{ annotation, method, want string }{
		{`requires \result >= 0;`, "Pick(a int) int", `\result is only allowed`},
		{`ensures \old(\result) >= 0;`, "Pick(a int) int", "no value at method entry"},
		{`ensures \old(out) >= 0;`, "Pick(a int) (out int)", "no value at method entry"},
		{`ensures \result == arg;`, "Pick(a int) int", `unknown identifier "arg"`},
		{`ensures \result == 0;`, "Pick(a bool) int", "unsupported interface contract signature"},
		{`assigns \nothing;`, "Pick(a int) int", "only requires and ensures"},
		{`terminates \true;`, "Pick(a int) int", "only requires and ensures"},
		{`ensures \true;`, "", "not a function or a declared interface method"},
	} {
		t.Run(tc.annotation+tc.method, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "input.go")
			writeFixture(t, path, "package p\ntype Picker interface {\n/*@ "+tc.annotation+" */\n"+tc.method+"\n}\nfunc other(){}\n")
			src, err := readSource(token.NewFileSet(), path, "", false)
			if err != nil {
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected %q, got %v", tc.want, err)
				}
				return
			}
			tr, err := Translate(src, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if len(tr.Diagnostics) != 1 || tr.Diagnostics[0].Warning || !strings.Contains(tr.Diagnostics[0].Message, tc.want) {
				t.Fatalf("expected %q, got %+v", tc.want, tr.Diagnostics)
			}
		})
	}
}
