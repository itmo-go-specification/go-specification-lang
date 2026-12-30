package whyml

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gpma/framework/data"
	"gpma/framework/errors"
	"gpma/framework/plugin/whyml/testdata/interfaces/negative"
	"gpma/framework/plugin/whyml/testdata/interfaces/positive"
)

func TestInterfaceValues(t *testing.T) {
	for _, a := range []int{math.MinInt, -1, 0, 1, math.MaxInt} {
		b := ^a // Always distinct, including at the limits of int.
		if got := positive.Copy(a, b); got != a {
			t.Errorf("Copy(%d, %d) = %d, want %d", a, b, got, a)
		}
		for _, flag := range []bool{false, true} {
			want, extracted := b, 0
			if flag {
				want, extracted = a, a
			}
			if got := positive.Choose(flag, a, b); got != want {
				t.Errorf("Choose(%t, %d, %d) = %d, want %d", flag, a, b, got, want)
			}
			if got := positive.Guard(flag, a, b); got != want {
				t.Errorf("Guard(%t, %d, %d) = %d, want %d", flag, a, b, got, want)
			}
			if got, ok := positive.Extract(flag, a); got != extracted || ok != flag {
				t.Errorf("Extract(%t, %d) = (%d, %t), want (%d, %t)", flag, a, got, ok, extracted, flag)
			}
		}
	}
}

func TestInterfaceCounterexamples(t *testing.T) {
	if got := negative.WrongResult(1, 2); got != 2 {
		t.Errorf("WrongResult(1, 2) = %d, want 2 to contradict the postcondition", got)
	}
	if got := negative.BadArgument(); got != 0 {
		t.Errorf("BadArgument() = %d, want 0 from Pick(0) outside its contract", got)
	}
	t.Run("nil interface", func(t *testing.T) {
		defer func() {
			err, ok := recover().(runtime.Error)
			if !ok || !strings.Contains(err.Error(), "nil pointer") {
				t.Errorf("expected a nil interface call panic, got %v", err)
			}
		}()
		negative.NilCall()
	})
	t.Run("different dynamic type", func(t *testing.T) {
		defer func() {
			if p := recover(); p == nil {
				t.Error("expected a failed type assertion")
			} else if _, ok := p.(*runtime.TypeAssertionError); !ok {
				t.Errorf("unexpected panic: %v", p)
			}
		}()
		_ = negative.WrongType()
	})
}

func interfaceSource(t *testing.T, name string) *data.ASTData {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", "interfaces", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	src, err := readSource(token.NewFileSet(), path, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestInterfaceContracts(t *testing.T) {
	for file, want := range map[string]map[string]string{
		"positive/dispatch.go": {
			"Keep.Pick": "kept", "Replace.Pick": "replaced", "Choose": "first second",
			"Copy": "copied", "Guard": "empty present", "Extract": "found absent",
		},
		"negative/failures.go": {"Replace.Pick": "requires:positive replaced", "WrongResult": "requires:allowed wrong"},
	} {
		t.Run(file, func(t *testing.T) {
			src := interfaceSource(t, file)
			got := map[string]string{}
			for _, decl := range src.File.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				info := src.TryGetNodeInfo(fd)
				if info == nil || info.FuncContract == nil {
					continue
				}
				name := fd.Name.Name
				if fd.Recv != nil {
					name = types.ExprString(fd.Recv.List[0].Type) + "." + name
				}
				var labels []string
				for _, clause := range info.FuncContract.Requires {
					labels = append(labels, "requires:"+clause.Label)
				}
				for _, clause := range info.FuncContract.Ensures {
					labels = append(labels, clause.Label)
				}
				got[name] = strings.Join(labels, " ")
			}
			if !maps.Equal(got, want) {
				t.Errorf("contracts by declaration: got %v, want %v", got, want)
			}
		})
	}
}

func TestInterfaceMethodSets(t *testing.T) {
	for _, tc := range []struct{ name, method, reason string }{
		{"missing", "", "missing method Pick"},
		{"signature", "func (v Value) Pick(x bool) int { return 0 }", "wrong type for method Pick"},
		{"pointer only", "func (v *Value) Pick(x int) int { return x }", "pointer receiver"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFixture(t, "input.go", `package p
type Picker interface { Pick(int) int }
type Value int
`+tc.method+`
var _ Picker = Value(1)
`)
			_, err := Translate(parseAndBind(t, "input.go"), Options{})
			if err == nil || !strings.Contains(err.Error(), "type checking failed") || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want go/types error %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestInterfaceUnsupported(t *testing.T) {
	for _, tc := range []struct{ name, decl, function, reason string }{
		{"typed nil", "", "func bad() bool { return any((*int)(nil)) == nil }", "conversion from *int to any"},
		{"channel", "type Pipe chan int", "func bad() { _ = any(Pipe(nil)) }", "conversion from p.Pipe to any"},
		{"open parameter", "type Picker interface{ Pick(int) int }", "func bad(v Picker) int { return v.Pick(1) }", "type p.Picker is not supported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFixture(t, "input.go", "package p\n"+tc.decl+"\nfunc good() int { return 1 }\n"+tc.function)
			p := NewWhyMLPlugin()
			if err := p.Configure(map[string]any{"prove": true, "why3": "missing"}); err != nil {
				t.Fatal(err)
			}
			r := p.Process(parseAndBind(t, "input.go"))
			if r.FatalError != nil || !r.HasCriticalErrors() {
				t.Fatalf("expected translation rejection, got %+v", r)
			}
			found := false
			for _, d := range r.Errors {
				if d.Severity == errors.SeverityCritical && d.Position.Line == 4 && strings.Contains(d.Message, tc.reason) {
					found = true
				}
			}
			if !found {
				t.Errorf("want %q at line 4, got %s", tc.reason, diagnostics(r))
			}
			if _, err := os.Stat("input.mlw"); !os.IsNotExist(err) {
				t.Errorf("unexpected partial output: %v", err)
			}
		})
	}
}
