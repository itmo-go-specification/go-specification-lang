package whyml

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtocolTranslation(t *testing.T) {
	text, diags := translateSource(t, `package p
func emit(v int,c chan<- int){c<-v;c<-v+1}
/*@ ensures \result == x+1; */
func run(x int)int{ c:=make(chan int);go emit(x,c); <-c;return <-c }`)
	if len(diags) != 0 {
		t.Fatal(diags)
	}
	assertContains(t, text, "let ghost run", "P.link world 0 1 0", "H.last", "(result = (x + 1))")
	if strings.Count(text, "P.transfer") != 2 || strings.Count(text, "H.make") != 1 || strings.Contains(text, "diverges") {
		t.Fatal(text)
	}
}

func TestProtocolRejected(t *testing.T) {
	for _, tc := range []struct{ name, decl, body, want string }{
		{"crossed", "func f(a,b <-chan int){<-b; <-a}", "b:=make(chan int);go f(c,b);c<-1;b<-2", "deadlock"},
		{"early", "func f(a <-chan int){<-a}", "c<-1;go f(c)", "deadlock"},
		{"short", "func f(a <-chan int){<-a}", "go f(c);c<-1;c<-2", "deadlock"},
		{"no sender", "", "<-c", "distinct sender"},
		{"no receiver", "", "c<-1", "distinct sender"},
		{"worker without channels", "func f(){}", "go f();<-c", "go requires a named worker"},
		{"duplicate writer", "func f(a chan<- int){a<-1}", "go f(c);go f(c);<-c; <-c", "multiple senders"},
		{"duplicate reader", "func f(a <-chan int){<-a}", "go f(c);go f(c);c<-1;c<-2", "multiple receivers"},
		{"copy", "", "d:=c; <-d", "channel copies"},
		{"direction", "func f(a chan int){<-a}", "go f(c);c<-1", "directed"},
		{"conditional", "func f(a <-chan int){<-a}", "if true{go f(c)};c<-1", "unsupported statement"},
		{"loop", "func f(a <-chan int){<-a}", "for i:=0;i<1;i++{go f(c)};c<-1", "go inside loop"},
		{"recursive", "func f(a <-chan int){go f(a)}", "go f(c);c<-1", "recursive spawn"},
		{"shared", "var global int", "c<-global", "shared state"},
		{"close", "", "close(c)", "expected a receive"},
		{"buffer", "", "d:=make(chan int,1); d<- <-c", "only make"},
		{"dynamic", "func f(a chan<- int,n int){for i:=0;i<n;i++{a<-i}}", "go f(c,n);<-c", "static bound"},
		{"select", "", "select{case <-c:}", "unsupported statement"},
		{"worker contract", "/*@ requires x>0; */\nfunc f(a chan<- int,x int){a<-x}", "go f(c,n);<-c", "only entry contracts"},
		{"statement contract", "func f(a chan<- int){a<-1}", "go f(c);<-c; /*@ returns \\false; */ return", "only entry contracts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, d := translateSource(t, "package p\n"+tc.decl+"\nfunc run(n int){ c:=make(chan int);"+tc.body+" }")
			if len(d) == 0 || d[0].Warning || !strings.Contains(d[0].Message, tc.want) || d[0].Pos.Line < 1 {
				t.Fatalf("expected %q, got %+v", tc.want, d)
			}
		})
	}
}

func TestWriteArtifactRenameFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "output.mlw")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeArtifact(target, "module M end"); err == nil {
		t.Fatal("expected rename over a directory to fail")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != "output.mlw" {
		t.Fatalf("unexpected files after failed write: %v", entries)
	}
}

func TestProtocolNoPartialProof(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("input.go", []byte("package p\nfunc good()int{return 1}\nfunc bad(){c:=make(chan int);<-c}"), 0644); err != nil {
		t.Fatal(err)
	}
	astData := parseAndBind(t, "input.go")
	for _, entry := range []string{"", "missing"} {
		p := NewWhyMLPlugin()
		if err := p.Configure(map[string]any{"entry": entry, "prove": true, "why3": "missing"}); err != nil {
			t.Fatal(err)
		}
		if r := p.Process(astData); !r.HasCriticalErrors() || r.FatalError != nil {
			t.Fatal(r)
		}
		if _, err := os.Stat("input.mlw"); !os.IsNotExist(err) {
			t.Error("partial module written")
		}
	}
}

func TestProtocolProof(t *testing.T) {
	if _, err := exec.LookPath("why3"); err != nil {
		t.Skip("why3 not installed")
	}
	core, _ := filepath.Abs("../../../whyml/goroutines/core")
	file, _ := filepath.Abs("../../../whyml-demo/goroutines/examples/finite.go")
	for _, tc := range []struct {
		entry string
		goals int
	}{
		{"Simple", 3}, {"Summer", 13}, {"Adder", 11}, {"EchoPair", 9}, {"ConsumePair", 5},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			t.Chdir(t.TempDir())
			p := NewWhyMLPlugin()
			if err := p.Configure(map[string]any{"output": "out.mlw", "entry": tc.entry, "core": core, "prove": true, "provers": "z3", "timeout": 5}); err != nil {
				t.Fatal(err)
			}
			r := p.Process(parseAndBind(t, file))
			if r.FatalError != nil {
				t.Fatal(r.FatalError)
			}
			var log []string
			for _, d := range r.Errors {
				log = append(log, d.Message)
			}
			t.Log(log)
			if r.HasCriticalErrors() || !strings.Contains(strings.Join(log, " "), fmt.Sprintf("%d of %d verification conditions proved", tc.goals, tc.goals)) {
				t.Fatal("unexpected proof result")
			}
		})
	}
	t.Run("automatic file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("GPMA_WHYML_CORE", "")
		p := NewWhyMLPlugin()
		if err := p.Configure(map[string]any{"output": "out.mlw", "prove": true, "provers": "z3", "timeout": 5, "diagram": true}); err != nil {
			t.Fatal(err)
		}
		r := p.Process(parseAndBind(t, file))
		if r.HasCriticalErrors() {
			t.Fatal(r.FatalError, diagnostics(r))
		}
		assertContains(t, diagnostics(r), "41 of 41 verification conditions proved", "skipped:", "protocol entries: Simple, Summer, Adder, EchoPair, ConsumePair")
		if strings.Count(artifact(t, "out.mmd"), "subgraph ") != 5 {
			t.Fatal("expected 5 concurrent entries")
		}
	})
	t.Run("wrong postcondition", func(t *testing.T) {
		t.Chdir(t.TempDir())
		src := `package p
func send(v int,c chan<- int){c<-v+1}
/*@ ensures \result == v; */
func entry(v int)int{ c:=make(chan int);go send(v,c);return <-c }`
		if err := os.WriteFile("bad.go", []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		p := NewWhyMLPlugin()
		if err := p.Configure(map[string]any{"core": core, "prove": true, "provers": "z3", "timeout": 1}); err != nil {
			t.Fatal(err)
		}
		r := p.Process(parseAndBind(t, "bad.go"))
		for _, d := range r.Errors {
			if strings.Contains(d.Message, "not proved: ensures") && d.Position.Line == 3 && r.HasCriticalErrors() {
				return
			}
			t.Log(d.Message)
		}
		t.Fatal("missing source diagnostic")
	})
}

func TestProtocolWorkerFile(t *testing.T) {
	t.Chdir(t.TempDir())
	files := map[string]string{
		"entry.go": `package p
/*@ ensures \result == v; */
func run(v int)int{c:=make(chan int);go emit(v,c);return <-c}`,
		"worker.go": "package p\nfunc emit(v int,out chan<- int){out<-v}",
	}
	for file, src := range files {
		if err := os.WriteFile(file, []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
	}
	astData := parseAndBind(t, "entry.go")
	p := NewWhyMLPlugin()
	if err := p.Configure(map[string]any{"entry": "run", "workers": "worker.go", "output": "out/run.mlw"}); err != nil {
		t.Fatal(err)
	}
	if r := p.Process(astData); r.HasCriticalErrors() {
		t.Fatal(r)
	}
	raw, err := os.ReadFile("out/run.mlw")
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, string(raw), `[#"../worker.go" 2`, `[#"../entry.go" 3`, "P.transfer")
	if err := os.WriteFile("worker.go", []byte(files["worker.go"]+"\n/*@ assert false; */"), 0644); err != nil {
		t.Fatal(err)
	}
	if r := p.Process(astData); !r.HasCriticalErrors() {
		t.Error("ignored unbound worker annotation")
	}
}
