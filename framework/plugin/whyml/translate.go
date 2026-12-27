// Package whyml translates annotated Go code to WhyML so that it can be
// verified with Why3.
//
// The translation follows the Go specification (https://go.dev/ref/spec):
//
//   - all integer types are translated to the unbounded WhyML int: integer
//     overflow (wrap-around) and conversions between integer types are not
//     modelled yet; `/` truncates towards zero and `%` has the sign of the
//     dividend (int.ComputerDivision, as in Go);
//   - division by zero, out-of-range indexing and explicit panics are run-time
//     panics, which become proof obligations;
//   - function calls in an expression are evaluated left to right; WhyML
//     leaves the order of evaluation of application arguments to the
//     implementation, so operands containing calls are let-bound in Go order;
//   - assignments have two phases (operands first, then stores from left to
//     right);
//   - `continue` runs the post statement of a `for` loop and `break` inside a
//     `switch` leaves the switch, unlike the native WhyML `continue`/`break`;
//   - function parameters are mutable local variables in Go.
//
// Annotations come from the GOSL IR (gpma/framework/gosl/ir) already bound to
// the Go AST. Specification terms are mathematical (unbounded) integers, as
// in ACSL.
package whyml

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
)

// Options configure the translation.
type Options struct {
	// SourcePath is the Go file path written in WhyML location attributes.
	// Why3 resolves it relative to the directory of the generated .mlw file.
	SourcePath string
	// ModuleName is the name of the generated WhyML module.
	ModuleName string
	// Entry limits verification to a closed protocol and its spawned workers.
	Entry string
	// WorkerFiles lists additional files in the same directory (entry mode).
	WorkerFiles []string
	// Diagram requests a Mermaid graph of successfully translated protocols.
	Diagram bool
}

// Diagnostic is a translation problem located in the Go source.
type Diagnostic struct {
	Pos     token.Position
	Message string
	Warning bool
	Manual  bool // Unannotated protocol outside automatic translation scope.
}

// Result of a translation.
type Result struct {
	Module       string // the WhyML module (contents of the .mlw file)
	Diagnostics  []Diagnostic
	UsesChannels bool
	Entries      []string
	Mermaid      string
}

type unsupportedError struct {
	pos    token.Pos
	msg    string
	manual bool
}

type translator struct {
	astData *data.ASTData
	fset    *token.FileSet
	info    *types.Info
	opts    Options
	nodes   map[ast.Node]*data.AdditionalInfo
	entries []string
	graph   strings.Builder

	variants     []variant
	boxed        bool
	usesSlices   bool
	usesStrings  bool
	usesChannels bool
	concurrent   map[*types.Func]bool
	workers      map[*types.Func]*funcDecl
	expanded     map[*types.Func]bool

	diags      []Diagnostic
	exceptions []string
	goals      []string
	funcNames  map[*types.Func]string
	globalUsed map[string]bool

	logicNames map[string]string // ACSL logic declaration -> WhyML name

	fn *funcState
}

// Translate converts the functions of a Go file into a WhyML module.
func Translate(astData *data.ASTData, opts Options) (*Result, error) {
	pkg, err := loadSources(filepath.Dir(sourceName(astData)), astData, opts.WorkerFiles)
	if err != nil {
		return nil, err
	}
	return pkg.translate(astData, opts), nil
}

func (pkg *sourcePackage) translate(astData *data.ASTData, opts Options) *Result {
	t := &translator{
		astData:    astData,
		info:       pkg.info,
		workers:    pkg.workers,
		nodes:      pkg.nodes,
		fset:       astData.FileSet,
		opts:       opts,
		funcNames:  map[*types.Func]string{},
		globalUsed: map[string]bool{},
		logicNames: map[string]string{},
	}
	if t.opts.ModuleName == "" {
		t.opts.ModuleName = moduleNameFor(t.fset.File(astData.File.Pos()).Name())
	}
	if t.opts.SourcePath == "" {
		t.opts.SourcePath = t.fset.File(astData.File.Pos()).Name()
	}

	module := t.module()
	return &Result{Module: module, Diagnostics: t.diags, UsesChannels: t.usesChannels, Entries: t.entries, Mermaid: t.graph.String()}
}

// ---------------------------------------------------------------------------
// diagnostics

func (t *translator) unsupported(at ast.Node, format string, args ...interface{}) {
	pos := token.NoPos
	if at != nil {
		pos = at.Pos()
	}
	panic(unsupportedError{pos: pos, msg: fmt.Sprintf(format, args...)})
}

func (t *translator) warn(at ast.Node, format string, args ...interface{}) {
	t.diags = append(t.diags, Diagnostic{
		Pos:     t.fset.Position(at.Pos()),
		Message: fmt.Sprintf(format, args...),
		Warning: true,
	})
}

// ---------------------------------------------------------------------------
// names

var whymlKeywords = map[string]bool{
	"abstract": true, "absurd": true, "alias": true, "any": true, "as": true,
	"assert": true, "assume": true, "at": true, "axiom": true, "begin": true,
	"break": true, "by": true, "check": true, "clone": true, "coinductive": true,
	"constant": true, "continue": true, "diverges": true, "do": true, "done": true,
	"downto": true, "else": true, "end": true, "ensures": true, "epsilon": true,
	"exception": true, "exists": true, "export": true, "false": true, "float": true,
	"for": true, "forall": true, "fun": true, "function": true, "ghost": true,
	"goal": true, "if": true, "import": true, "in": true, "inductive": true,
	"invariant": true, "label": true, "lemma": true, "let": true, "match": true,
	"meta": true, "module": true, "mutable": true, "not": true, "old": true,
	"partial": true, "predicate": true, "private": true, "pure": true,
	"raise": true, "raises": true, "range": true, "reads": true, "rec": true,
	"ref": true, "requires": true, "result": true, "return": true, "returns": true,
	"scope": true, "so": true, "then": true, "theory": true, "to": true,
	"true": true, "try": true, "type": true, "use": true, "val": true,
	"variant": true, "while": true, "with": true, "writes": true,
	// identifiers of the generated code and imported theories
	"length": true, "elts": true, "div": true, "mod": true, "permut_all": true,
	"go_string_equal": true, "go_byte_at": true,
	"permut_sub": true, "permut": true, "exchange": true, "power": true,
}

// lident turns a Go identifier into a valid WhyML value identifier, which must
// start with a lower-case letter. Collisions are resolved by the callers.
func lident(name string) string {
	if name == "" || name == "_" {
		return "us_"
	}
	r := []rune(name)
	if unicode.IsUpper(r[0]) {
		r[0] = unicode.ToLower(r[0])
		name = string(r)
	}
	if whymlKeywords[name] {
		name += "_"
	}
	return name
}

func moduleNameFor(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var sb strings.Builder
	upper := true
	for _, r := range base {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			sb.WriteRune(unicode.ToUpper(r))
			upper = false
		} else {
			sb.WriteRune(r)
		}
	}
	name := sb.String()
	if name == "" || !unicode.IsLetter([]rune(name)[0]) {
		name = "M" + name
	}
	return name
}

func (t *translator) freshGlobal(base string) string {
	name := base
	for i := 1; t.globalUsed[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	t.globalUsed[name] = true
	return name
}

func (t *translator) newException(base string) string {
	r := []rune(base)
	r[0] = unicode.ToUpper(r[0])
	name := t.freshGlobal(string(r))
	t.exceptions = append(t.exceptions, name)
	return name
}

// ---------------------------------------------------------------------------
// locations

// loc renders a Why3 source location attribute for a Go node. Why3 columns
// are 0-based, Go columns 1-based.
func (t *translator) loc(n ast.Node) string {
	return t.locRange(n.Pos(), n.End())
}

func (t *translator) locRange(from, to token.Pos) string {
	s := t.fset.Position(from)
	e := t.fset.Position(to)
	path := t.opts.SourcePath
	if file := t.fset.File(from); file != nil && file != t.fset.File(t.astData.File.Pos()) {
		path = filepath.Join(filepath.Dir(path), filepath.Base(file.Name()))
	}
	return fmt.Sprintf("[#%q %d %d %d %d]", path, s.Line, s.Column-1, e.Line, e.Column-1)
}

// specLoc renders the location of an annotation from its IR span (file offsets).
func (t *translator) specLoc(sp specir.Span) string {
	f := t.fset.File(t.astData.File.Pos())
	if f == nil || sp.Start < 0 || sp.End > f.Size() || sp.End < sp.Start {
		return ""
	}
	return t.locRange(f.Pos(sp.Start), f.Pos(sp.End))
}

// ---------------------------------------------------------------------------
// module

type funcDecl struct {
	decl *ast.FuncDecl
	obj  *types.Func
	name string
}

func (t *translator) module() string {
	t.collectVariants()
	var funcs []*funcDecl
	for _, d := range t.astData.File.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		obj, _ := t.info.Defs[fd.Name].(*types.Func)
		if obj == nil {
			continue
		}
		base := lident(fd.Name.Name)
		if fd.Recv != nil {
			if t.opts.Entry != "" {
				continue
			}
			sig := obj.Type().(*types.Signature)
			recv := sig.Recv().Type()
			valid := t.tag(recv) != "" && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.Int]) && !hasCommunication(fd.Body)
			for p := range sig.Params().Variables() {
				valid = valid && types.Identical(p.Type(), types.Typ[types.Int])
			}
			if !valid {
				t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(fd.Pos()), Message: "unsupported method " + fd.Name.Name})
				continue
			}
			base = lident(types.ExprString(fd.Recv.List[0].Type)) + "_" + base
		}
		f := &funcDecl{decl: fd, obj: obj, name: t.freshGlobal(base)}
		t.funcNames[obj] = f.name
		funcs = append(funcs, f)
	}

	logic := t.logicDecls()

	roots := t.protocolEntries(funcs)
	groups := t.callGroups(roots)
	diverging := t.divergingFuncs(roots, groups)

	var bodies []string
	for _, g := range groups {
		bodies = append(bodies, t.funcGroup(g, diverging))
	}

	if t.opts.Entry == "" {
		for _, f := range funcs {
			obj := f.obj
			if t.workers[obj] != nil && !t.expanded[obj] {
				t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(f.decl.Pos()), Manual: t.astData.TryGetNodeInfo(f.decl) == nil, Message: "worker " + obj.Name() + " has no verified entry"})
			}
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "(* Generated by the GPMA whyml plugin from %s. *)\n", t.opts.SourcePath)
	fmt.Fprintf(&sb, "module %s\n", t.opts.ModuleName)
	// mach.int.Int: int.Int, int.ComputerDivision, and program division and
	// modulo that require a non-zero divisor.
	sb.WriteString("  use mach.int.Int\n")
	if t.usesChannels {
		sb.WriteString("  use channel.History as H\n  use progress.Progress as P\n")
	}
	if t.usesSlices {
		sb.WriteString("  use array.Array\n")
		sb.WriteString("  use array.ArraySwap\n")
		sb.WriteString("  use array.ArrayExchange\n")
		sb.WriteString("  use array.ArrayPermut\n")
	}
	if t.usesStrings {
		sb.WriteString(stringPrelude)
	}
	sb.WriteString("\n")
	if t.boxed {
		sb.WriteString("  type go_interface = BoxNil")
		for _, v := range t.variants {
			fmt.Fprintf(&sb, " | %s int", v.tag)
		}
		sb.WriteString("\n")
	}
	for _, e := range t.exceptions {
		fmt.Fprintf(&sb, "  exception %s\n", e)
	}
	if len(t.exceptions) > 0 {
		sb.WriteString("\n")
	}
	for _, l := range logic {
		sb.WriteString(indentLines(l, "  "))
		sb.WriteString("\n")
	}
	for _, goal := range t.goals {
		sb.WriteString(indentLines(goal, "  "))
	}
	if len(t.goals) > 0 {
		sb.WriteString("\n")
	}
	for _, b := range bodies {
		sb.WriteString(indentLines(b, "  "))
		sb.WriteString("\n")
	}
	sb.WriteString("end\n")
	return sb.String()
}

func indentLines(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// callGroups orders functions so that callees come first. Mutually recursive
// functions (strongly connected components) form one group.
func (t *translator) callGroups(funcs []*funcDecl) [][]*funcDecl {
	byObj := map[*types.Func]*funcDecl{}
	for _, f := range funcs {
		byObj[f.obj] = f
	}
	callees := map[*funcDecl][]*funcDecl{}
	for _, f := range funcs {
		ast.Inspect(f.decl.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				for _, m := range t.methodTargets(call) {
					if g := byObj[m]; g != nil {
						callees[f] = append(callees[f], g)
					}
				}
				if g := byObj[t.calledFunc(call)]; g != nil {
					callees[f] = append(callees[f], g)
				}
			}
			return true
		})
	}

	// Tarjan's algorithm; components are produced callees first.
	index := map[*funcDecl]int{}
	low := map[*funcDecl]int{}
	onStack := map[*funcDecl]bool{}
	var stack []*funcDecl
	var groups [][]*funcDecl
	next := 0
	var visit func(f *funcDecl)
	visit = func(f *funcDecl) {
		index[f], low[f] = next, next
		next++
		stack = append(stack, f)
		onStack[f] = true
		for _, g := range callees[f] {
			if _, seen := index[g]; !seen {
				visit(g)
				low[f] = min(low[f], low[g])
			} else if onStack[g] {
				low[f] = min(low[f], index[g])
			}
		}
		if low[f] == index[f] {
			var group []*funcDecl
			for {
				g := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[g] = false
				group = append(group, g)
				if g == f {
					break
				}
			}
			// keep source order inside a group
			sort.Slice(group, func(i, j int) bool { return group[i].decl.Pos() < group[j].decl.Pos() })
			groups = append(groups, group)
		}
	}
	for _, f := range funcs {
		if _, seen := index[f]; !seen {
			visit(f)
		}
	}
	return groups
}

// divergingFuncs computes the functions that need a `diverges` clause: they
// contain a `for` loop without `loop variant`, are recursive (GOSL has no
// `decreases` clause yet), or call such a function.
func (t *translator) divergingFuncs(funcs []*funcDecl, groups [][]*funcDecl) map[*types.Func]bool {
	div := map[*types.Func]bool{}
	for _, g := range groups {
		recursive := len(g) > 1
		for _, f := range g {
			ast.Inspect(f.decl.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.ForStmt:
					if info := t.astData.TryGetNodeInfo(n); info == nil || info.LoopSpec == nil || info.LoopSpec.Variant == nil {
						div[f.obj] = true
					}
				case *ast.CallExpr:
					for _, m := range t.methodTargets(n) {
						if div[m] {
							div[f.obj] = true
						}
						if m == f.obj {
							recursive = true
						}
					}
					if callee := t.calledFunc(n); callee != nil {
						if callee == f.obj {
							recursive = true
						}
						if div[callee] {
							div[f.obj] = true
						}
					}
				}
				return true
			})
		}
		for _, f := range g {
			if recursive || div[f.obj] {
				for _, h := range g {
					div[h.obj] = true
				}
			}
		}
	}
	return div
}

func (t *translator) calledFunc(call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		id = fun
	default:
		return nil
	}
	f, _ := t.info.Uses[id].(*types.Func)
	return f
}

func (t *translator) funcGroup(group []*funcDecl, diverging map[*types.Func]bool) string {
	rec := len(group) > 1
	for _, f := range group {
		if t.callsItself(f) {
			rec = true
		}
	}
	var sb strings.Builder
	first := true
	for _, f := range group {
		if f.decl.Recv != nil && diverging[f.obj] {
			t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(f.decl.Pos()), Message: "method termination required"})
			continue
		}
		text := t.function(f, diverging[f.obj])
		if strings.Contains(text, kwPlaceholder) {
			kw := "let"
			if rec {
				kw = "let rec"
				if !first {
					kw = "with"
				}
			}
			first = false
			text = strings.Replace(text, kwPlaceholder, kw, 1)
		}
		sb.WriteString(text)
		sb.WriteString("\n")
	}
	return sb.String()
}

func (t *translator) callsItself(f *funcDecl) bool {
	found := false
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && t.calledFunc(call) == f.obj {
			found = true
		}
		return !found
	})
	return found
}
