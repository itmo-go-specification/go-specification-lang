package whyml

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// varInfo is a Go variable visible to the translation.
type varInfo struct {
	name    string // WhyML name
	typ     types.Type
	mutable bool // bound with `let ref`
	// entry, for a parameter assigned in the body, is the WhyML parameter
	// holding the value passed by the caller; name is then a local `ref`.
	entry string
}

// scope maps Go names to variables; annotations refer to variables by name.
type scope struct {
	parent *scope
	names  map[string]*varInfo
}

func (s *scope) lookup(name string) *varInfo {
	for ; s != nil; s = s.parent {
		if v, ok := s.names[name]; ok {
			return v
		}
	}
	return nil
}

// target is a statement that `break` or `continue` may refer to.
type target struct {
	isLoop   bool
	label    string
	hasPost  bool // a for loop with a post statement
	breakExc string
	contExc  string
}

type funcState struct {
	decl               *funcDecl
	vars               map[types.Object]*varInfo
	used               map[string]bool
	scope              *scope
	targets            []*target
	statementContracts []statementContractState
	exitStatus         string
	exitChecks         []string
	results            []*varInfo // named results, nil if unnamed
	resultNames        []string   // result binders in the function contract
	resTypes           []types.Type
	assigned           map[types.Object]bool
	tmp                int
}

func (t *translator) fresh(base string) string {
	fs := t.fn
	name := base
	for i := 1; fs.used[name] || t.globalUsed[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	fs.used[name] = true
	return name
}

func (t *translator) tmp(prefix string) string {
	t.fn.tmp++
	return t.fresh(fmt.Sprintf("%s%d", prefix, t.fn.tmp))
}

func (t *translator) pushScope() {
	t.fn.scope = &scope{parent: t.fn.scope, names: map[string]*varInfo{}}
}
func (t *translator) popScope() { t.fn.scope = t.fn.scope.parent }

// declare introduces a Go variable in the current scope.
func (t *translator) declare(id *ast.Ident, obj types.Object) *varInfo {
	v := &varInfo{
		name:    t.fresh(lident(id.Name)),
		typ:     obj.Type(),
		mutable: t.fn.assigned[obj],
	}
	if _, isSlice := sliceElem(obj.Type()); isSlice && v.mutable {
		t.unsupported(id, "reassigning slice variable %s is not supported", id.Name)
	}
	t.fn.vars[obj] = v
	if id.Name != "_" {
		t.fn.scope.names[id.Name] = v
	}
	return v
}

func (t *translator) varOf(id *ast.Ident) *varInfo {
	obj := t.info.Uses[id]
	if obj == nil {
		obj = t.info.Defs[id]
	}
	if v := t.fn.vars[obj]; v != nil {
		return v
	}
	if _, isVar := obj.(*types.Var); isVar {
		t.unsupported(id, "package-level variable %s is not supported", id.Name)
	}
	t.unsupported(id, "identifier %s is not supported here", id.Name)
	return nil
}

// assignedObjects returns the local variables that are assigned after their
// declaration; they become `let ref` variables.
func (t *translator) assignedObjects(body *ast.BlockStmt) map[types.Object]bool {
	res := map[types.Object]bool{}
	mark := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if obj := t.info.Uses[id]; obj != nil {
				res[obj] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				mark(l) // for `:=`, only redeclared variables are in Uses
			}
		case *ast.IncDecStmt:
			mark(n.X)
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				if n.Key != nil {
					mark(n.Key)
				}
				if n.Value != nil {
					mark(n.Value)
				}
			}
		case *ast.FuncLit:
			t.unsupported(n, "function literals are not supported")
		}
		return true
	})
	return res
}

// kwPlaceholder starts a translated function; funcGroup replaces it with
// `let`, `let rec` or `with` once it knows which functions were translated.
const kwPlaceholder = "\x00KW\x00"

func (t *translator) exitStatus() string {
	if t.fn.exitStatus == "" {
		t.fn.exitStatus = t.fresh("exit_status")
	}
	return t.fn.exitStatus
}

func (t *translator) function(f *funcDecl) (out string) {
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(unsupportedError)
			if !ok {
				panic(r)
			}
			pos := t.fset.Position(u.pos)
			if !u.pos.IsValid() {
				pos = t.fset.Position(f.decl.Pos())
			}
			t.diags = append(t.diags, Diagnostic{Pos: pos, Manual: u.manual && t.astData.TryGetNodeInfo(f.decl) == nil, Message: fmt.Sprintf("%s (function %s not translated)", u.msg, f.decl.Name.Name)})
			out = fmt.Sprintf("(* %s: not translated: %s *)\n", f.decl.Name.Name, strings.ReplaceAll(u.msg, "*)", "* )"))
		}
	}()

	sig := f.obj.Type().(*types.Signature)
	fs := &funcState{
		decl:     f,
		vars:     map[types.Object]*varInfo{},
		used:     map[string]bool{},
		assigned: t.assignedObjects(f.decl.Body),
	}
	t.fn = fs
	defer func() { t.fn = nil }()
	t.pushScope()

	var header strings.Builder
	world := ""
	if t.concurrent[f.obj] {
		t.usesChannels = true
		world = t.fresh("world")
		fmt.Fprintf(&header, "%s ghost %s (%s: P.run)", kwPlaceholder, f.name, world)
	} else {
		fmt.Fprintf(&header, "%s %s", kwPlaceholder, f.name)
	}

	var prologue []string
	var params []*ast.Ident
	for _, field := range f.decl.Type.Params.List {
		if len(field.Names) == 0 {
			params = append(params, ast.NewIdent("_"))
			continue
		}
		params = append(params, field.Names...)
	}
	res := sig.Results()
	// Tuple binders in returns must not shadow parameters used in assumptions.
	fs.resultNames = make([]string, res.Len())
	for i := range fs.resultNames {
		fs.resultNames[i] = resultName(res.Len(), i)
		fs.used[fs.resultNames[i]] = true
	}
	// In contracts, parameters denote the values passed by the caller.
	entryScope := &scope{names: map[string]*varInfo{}}
	var binders []string
	for i, id := range params {
		pv := sig.Params().At(i)
		v := t.declare(id, pv)
		binder := v.name + ": " + t.whyType(pv.Type(), id)
		binders = append(binders, binder)
		fmt.Fprintf(&header, " (%s)", binder)
		entryScope.names[id.Name] = &varInfo{name: v.name, typ: v.typ}
		if v.mutable {
			// Go parameters are mutable local variables.
			v.entry = v.name
			v.name = t.fresh(v.name)
			prologue = append(prologue, fmt.Sprintf("let ref %s = %s in", v.name, v.entry))
		}
	}
	if len(params) == 0 {
		header.WriteString(" ()")
	}

	var resTypes []string
	for i := 0; i < res.Len(); i++ {
		fs.resTypes = append(fs.resTypes, res.At(i).Type())
		resTypes = append(resTypes, t.whyType(res.At(i).Type(), f.decl.Type.Results))
	}
	switch len(resTypes) {
	case 0:
		header.WriteString(" : unit")
	case 1:
		header.WriteString(" : " + resTypes[0])
	default:
		header.WriteString(" : (" + strings.Join(resTypes, ", ") + ")")
	}

	// Named results are variables initialised to their zero value.
	contractScope := entryScope
	if res.Len() > 0 && res.At(0).Name() != "" {
		resultScope := &scope{parent: contractScope, names: map[string]*varInfo{}}
		i := 0
		for _, field := range f.decl.Type.Results.List {
			for _, id := range field.Names {
				obj := t.info.Defs[id]
				v := &varInfo{name: t.fresh(lident(id.Name)), typ: obj.Type(), mutable: true}
				fs.vars[obj] = v
				fs.results = append(fs.results, v)
				t.fn.scope.names[id.Name] = v
				prologue = append(prologue, fmt.Sprintf("let ref %s = %s in", v.name, t.zeroValue(obj.Type(), id)))
				if id.Name != "_" {
					// In postconditions, a named result denotes the returned value.
					resultScope.names[id.Name] = &varInfo{name: fs.resultNames[i], typ: obj.Type()}
				}
				i++
			}
		}
		contractScope = resultScope
	}

	var contract, goals []string
	effects := t.effects[f.obj]
	hasExits := false
	if info := t.astData.TryGetNodeInfo(f.decl); info != nil && info.FuncContract != nil {
		fc := info.FuncContract
		pre := &specCtx{scope: entryScope}
		post := &specCtx{scope: contractScope, results: fs.resultNames, resTypes: fs.resTypes, post: true}
		addClauses := func(name, guard string, requires, ensures, exits []specir.NamedPredicate) {
			for _, r := range requires {
				p := t.contractClause("requires", name, guard, r, pre)
				contract = append(contract, "requires { "+p+" }")
			}
			for _, e := range ensures {
				p := t.contractClause("ensures", name, guard, e, post)
				if len(fs.resultNames) > 1 {
					contract = append(contract, fmt.Sprintf("returns { (%s) -> %s }", strings.Join(fs.resultNames, ", "), p))
				} else {
					contract = append(contract, "ensures { "+p+" }")
				}
			}
			for _, e := range exits {
				// Validate even when this function cannot exit. A process
				// exit has no return value, including named results.
				c := &specCtx{scope: entryScope, post: true, exitStatus: t.exitStatus()}
				p := t.contractClause("exits", name, guard, e, c)
				if effects.exits {
					contract = append(contract, "raises { GoExit "+c.exitStatus+" -> "+p+" }")
					hasExits = true
				}
			}
		}
		addClauses("", "", fc.Requires, fc.Ensures, fc.Exits)
		var guards []string
		for _, b := range fc.Behaviors {
			// Behaviors may overlap. Resolve each guard in the entry scope,
			// where neither named results nor \result are available.
			var assumptions []string
			for _, a := range b.Assumes {
				assumptions = append(assumptions, t.pred(a.Expr, pre))
			}
			guard := strings.Join(assumptions, " /\\ ")
			guards = append(guards, guard)
			addClauses(b.Name, guard, b.Requires, b.Ensures, b.Exits)
			if b.Assigns.Specified {
				t.warn(f.decl, "assigns in behavior %s is not translated; Why3 computes the written locations itself", b.Name)
			}
		}
		if len(fc.BehaviorClauses) > 0 {
			goals = t.behaviorGoals(f.name, fc, pre, binders, guards)
		}
		if fc.Assigns.Kind != specir.LocSetNothing || len(fc.Assigns.Vars) > 0 {
			t.warn(f.decl, "assigns clauses are not translated; Why3 computes the written locations itself")
		}
	}
	if effects.exits && !hasExits {
		// Propagate the exception without promising a particular status.
		contract = append(contract, "raises { GoExit _ -> true }")
	}
	if effects.diverges && world == "" {
		contract = append(contract, "diverges")
	}

	var body []string
	if world != "" {
		body = t.protocolBody(f, world)
	} else {
		body = t.blockBody(f.decl.Body)
	}
	t.popScope()
	t.goals = append(t.goals, goals...)

	var sb strings.Builder
	sb.WriteString(header.String() + "\n")
	for _, c := range contract {
		sb.WriteString("  " + c + "\n")
	}
	sb.WriteString("=\n")
	for _, l := range prologue {
		sb.WriteString("  " + l + "\n")
	}
	for _, l := range body {
		sb.WriteString("  " + l + "\n")
	}
	if world != "" {
		return sb.String()
	}
	if res.Len() > 0 {
		// Go requires a terminating statement, so this point is unreachable.
		sb.WriteString("  absurd\n")
	} else {
		sb.WriteString("  ()\n")
	}
	return sb.String()
}

func resultName(n, i int) string {
	if n == 1 {
		return "result"
	}
	return fmt.Sprintf("result%d", i)
}

// clause translates one requires/ensures/invariant/assert predicate, adding
// its Go source location and label for Why3's reports.
func (t *translator) clause(kind string, np specir.NamedPredicate, c *specCtx) string {
	return t.contractClause(kind, "", "", np, c)
}

func (t *translator) contractClause(kind, behavior, guard string, np specir.NamedPredicate, c *specCtx) string {
	expl := kind
	if behavior != "" {
		expl += " behavior " + behavior
	}
	if np.Label != "" {
		expl += " " + np.Label
	}
	p := t.pred(np.Expr, c)
	if guard != "" {
		// Activation depends on entry values even when the body mutates a slice.
		// Statement guards already refer to the statement's entry label.
		if c.post && c.oldLabel == "" {
			guard = "(old (" + guard + "))"
		}
		p = "(" + guard + " -> " + p + ")"
	}
	return strings.TrimSpace(fmt.Sprintf("%s [@expl:%s] %s", t.specLoc(np.Span), expl, p))
}
