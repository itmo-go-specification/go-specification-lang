package whyml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gpma/framework/plugin"
)

func writeFixture(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func artifact(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func diagnostics(r *plugin.PluginResult) string {
	var out []string
	for _, d := range r.Errors {
		out = append(out, d.Message)
	}
	return strings.Join(out, "\n")
}

func TestProtocolAutoDiscovery(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFixture(t, "pkg/first.go", `package p
/*@ ensures \result == x; */
func First(x int)int{
 c:=make(chan int)
 go relay(x,c)
 <-c
 return <-c
}
func Another(x int)int{ c:=make(chan int);go emit(x,c);<-c;return <-c }`)
	writeFixture(t, "pkg/second.go", `package p
func relay(v int,out chan<- int){ go emit(v,out) }
/*@ ensures \result == v; */
func Second(v int)int{out:=make(chan int);go emit(v,out);<-out;return <-out}`)
	writeFixture(t, "pkg/third.go", "package p\nfunc emit(v int,c chan<- int){ c<-v;c<-v }")
	for _, name := range []string{"_other.go", ".other.go", "other_test.go"} {
		writeFixture(t, "pkg/"+name, "not Go")
	}
	writeFixture(t, "pkg/excluded.go", "//go:build linux && !linux\n\npackage p\nfunc invalid(){undefined()}")
	p := NewWhyMLPlugin()
	if err := p.Configure(map[string]any{"diagram": true}); err != nil {
		t.Fatal(err)
	}
	r := p.Process(parseAndBind(t, "pkg/first.go"))
	if r.HasCriticalErrors() {
		t.Fatal(r.FatalError, diagnostics(r))
	}
	assertContains(t, artifact(t, "pkg/first.mlw"), "let ghost first", "let ghost another", `[#"third.go" 2`, "(result = x)")
	graph := artifact(t, "pkg/first.mmd")
	assertContains(t, graph, `subgraph s0["First"]`, `subgraph s1["Another"]`, "s0p0 -.->|go L5| s0p1", "s0p1 -.->|go L2| s0p2", `s0p2 -->|"c C0 x2"| s0p0`)
	if err := p.Configure(map[string]any{"prove": false}); err != nil {
		t.Fatal(err)
	}
	r = p.ProcessPackage("pkg", "out")
	if r.HasCriticalErrors() {
		t.Fatal(r.FatalError, diagnostics(r))
	}
	assertContains(t, diagnostics(r), "3 translated, 0 skipped, 0 failed")
	assertContains(t, artifact(t, "out/Second.mlw"), "(result = v)", `[#"../pkg/third.go"`, `[#"../pkg/second.go"`)
	if got := artifact(t, "out/First.mmd"); !strings.Contains(graph, strings.TrimPrefix(got, "flowchart LR\n")) {
		t.Fatal(got)
	}
	if err := p.Configure(map[string]any{"diagram": false}); err != nil {
		t.Fatal(err)
	}
	r = p.ProcessPackage("pkg", "no_graph")
	if r.HasCriticalErrors() {
		t.Fatal(r.FatalError, diagnostics(r))
	}
	if _, err := os.Stat("no_graph/Second.mmd"); !os.IsNotExist(err) {
		t.Fatal("unexpected Mermaid file")
	}
}

func TestProtocolAutoDiagramDefault(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFixture(t, "p.go", `package p
func send(c chan<- int){c<-1}
func Value()int{c:=make(chan int);go send(c);return <-c}`)
	src := parseAndBind(t, "p.go")
	tr, err := Translate(src, Options{})
	if err != nil || tr.Mermaid != "" || len(tr.Entries) != 1 || tr.Entries[0] != "Value" {
		t.Fatal("expected one entry without a graph", tr, err)
	}
	p := NewWhyMLPlugin()
	if err := p.Configure(map[string]any{"prove": false}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []*plugin.PluginResult{p.Process(src), p.ProcessPackage(".", "out")} {
		if r.HasCriticalErrors() || strings.Contains(diagnostics(r), "Mermaid") {
			t.Fatal(r.FatalError, diagnostics(r))
		}
	}
	for _, stem := range []string{"p", "out/Value"} {
		assertContains(t, artifact(t, stem+".mlw"), "P.transfer")
		if _, err := os.Stat(stem + ".mmd"); !os.IsNotExist(err) {
			t.Fatal("unexpected Mermaid file", stem, err)
		}
	}
}

func TestProtocolAutoBlocked(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFixture(t, "main.go", `package p
func Blocked(){
 a,b:=make(chan int),make(chan int)
 go consume(a,b)
 a<-1
 b<-2
}
func Good(){ c:=make(chan int);go emit(c);<-c }`)
	writeFixture(t, "worker.go", `package p
func consume(a,b <-chan int){
 <-b
 <-a
}
func emit(c chan<- int){c<-42}`)
	p := NewWhyMLPlugin()
	if err := p.Configure(map[string]any{"prove": false}); err != nil {
		t.Fatal(err)
	}
	r := p.ProcessPackage(".", "out")
	if !r.HasCriticalErrors() {
		t.Fatal("deadlock accepted")
	}
	assertContains(t, diagnostics(r), "P0 Blocked send a[C0] at main.go:5:", "-> P1 consume receive b[C1] at worker.go:3:", "-> P0 Blocked (cycle)", "1 translated, 0 skipped, 1 failed")
	assertContains(t, artifact(t, "out/Good.mlw"), "P.transfer")
	if _, err := os.Stat("out/Blocked.mlw"); !os.IsNotExist(err) {
		t.Fatal("blocked module emitted")
	}
	for _, tc := range []struct{ body, want string }{
		{"c<-1;go read(c)", "P1 read waiting for go at input.go:3:"},
		{"go read(c);c<-1;c<-2", "P1 read (finished)"},
		{"<-c", "c declared at input.go:3:"},
	} {
		_, d := translateSource(t, "package p\nfunc read(c <-chan int){<-c}\nfunc client(){c:=make(chan int);"+tc.body+"}")
		if len(d) == 0 || !strings.Contains(d[0].Message, tc.want) {
			t.Fatal(tc, d)
		}
	}
}

func TestProtocolAutoScope(t *testing.T) {
	t.Chdir(t.TempDir())
	p := NewWhyMLPlugin()
	if err := p.Configure(map[string]any{"prove": false}); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, "entry.go", "package p\nfunc local(){}")
	if r := p.ProcessPackage(".", ""); !r.HasCriticalErrors() {
		t.Fatal("accepted empty selection")
	}
	writeFixture(t, "entry.go", `package p
func put(out chan<- int){out<-1}
func Slice()[]int{c:=make(chan int);go put(c);return []int{<-c}}`)
	if r := p.ProcessPackage(".", ""); !r.HasCriticalErrors() {
		t.Fatal("accepted skipped-only package")
	}
	writeFixture(t, "good.go", "package p\nfunc Value()int{c:=make(chan int);go put(c);return <-c}")
	r := p.ProcessPackage(".", "")
	if r.HasCriticalErrors() {
		t.Fatal(r.FatalError, diagnostics(r))
	}
	assertContains(t, diagnostics(r), "Slice: skipped:", "1 translated, 1 skipped, 0 failed")
	if err := p.Configure(map[string]any{"strict": true}); err != nil {
		t.Fatal(err)
	}
	if r := p.ProcessPackage(".", ""); !r.HasCriticalErrors() {
		t.Fatal("strict accepted skipped entry")
	}
	writeFixture(t, "entry.go", "package p\n/*@ requires x>0; */\nfunc put(x int,out chan<- int){out<-x}")
	writeFixture(t, "good.go", "package p\nfunc Value()int{c:=make(chan int);go put(1,c);return <-c}")
	r = NewWhyMLPlugin().Process(parseAndBind(t, "good.go"))
	if !r.HasCriticalErrors() || !strings.Contains(diagnostics(r), "only entry contracts") {
		t.Fatal("lost worker annotation", r.FatalError, diagnostics(r))
	}
}

func TestProtocolAutoCore(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	t.Setenv("GPMA_WHYML_CORE", "")
	discovered := filepath.Join(base, "repo/whyml/goroutines/core")
	override := filepath.Join(base, "other")
	for _, dir := range []string{discovered, override} {
		for _, name := range []string{"channel.mlw", "progress.mlw"} {
			writeFixture(t, filepath.Join(dir, name), "module Test end")
		}
	}
	check := func(config, want string) {
		t.Helper()
		dir, err := findCore(config, "repo/sub/p.go")
		if err != nil || dir != want {
			t.Fatalf("got %q %v, want %q", dir, err, want)
		}
	}
	check("", discovered)
	t.Setenv("GPMA_WHYML_CORE", override)
	check("", override)
	check(discovered, discovered)
	if _, err := findCore("missing", "repo/sub/p.go"); err == nil {
		t.Fatal("fell back from invalid explicit core")
	}
}
