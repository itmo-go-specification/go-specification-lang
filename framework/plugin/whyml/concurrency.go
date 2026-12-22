package whyml

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// A protocol is closed at its entry. Worker bodies are instantiated per go
// statement, so two calls of the same function have different process IDs.
type protocol struct {
	*translator
	processes []*process
	wires     []*wire
	active    map[*types.Func]bool
	budget    int
	result    string
}

type wire struct {
	name           string
	origin         *ast.Ident
	exchanges      int
	id             int
	writer, reader *process
	history        string
}

type process struct {
	name     string
	parent   *process
	spawn    *ast.GoStmt
	id       int
	started  bool
	channels map[types.Object]*wire
	values   map[types.Object]string
	queue    []operation
}

type operation struct {
	at      ast.Node
	child   *process // activation barrier
	channel *wire
	send    bool
	value   string // payload for send, fresh binding for receive
}

func hasChannelParam(f *types.Func) bool {
	for v := range f.Type().(*types.Signature).Params().Variables() {
		if _, ok := v.Type().Underlying().(*types.Chan); ok {
			return true
		}
	}
	return false
}

func (t *translator) protocolEntries(funcs []*funcDecl) []*funcDecl {
	t.concurrent = map[*types.Func]bool{}
	t.expanded = map[*types.Func]bool{}
	var roots []*funcDecl
	for _, f := range funcs {
		if t.workers[f.obj] != nil {
			continue
		}
		t.concurrent[f.obj] = isEntry(f.decl, t.info)
		if t.opts.Entry == "" || f.decl.Name.Name == t.opts.Entry {
			roots = append(roots, f)
		}
	}
	if t.opts.Entry != "" && (len(roots) != 1 || !t.concurrent[roots[0].obj]) {
		t.diags = append(t.diags, Diagnostic{Pos: t.fset.Position(t.astData.File.Pos()), Message: "expected a closed concurrent entry named " + t.opts.Entry})
	}
	return roots
}

// Only these explicitly classified limitations may be reported as skipped.
// Topology errors, deadlocks and failures during proof always stay critical.
func manualProtocol(at ast.Node, reason string) {
	panic(unsupportedError{pos: at.Pos(), msg: reason, manual: true})
}

func (t *translator) protocolBody(f *funcDecl, world string) []string {
	p := &protocol{translator: t, active: map[*types.Func]bool{}, budget: 2048, result: "()"}
	root := p.newProcess()
	root.started = true
	root.name = f.obj.Name()
	sig := f.obj.Type().(*types.Signature)
	for v := range sig.Results().Variables() {
		if v.Name() != "" || v.Type() != types.Typ[types.Int] {
			manualProtocol(f.decl, "protocol results must be unnamed ints")
		}
	}
	for param := range sig.Params().Variables() {
		if param.Type() != types.Typ[types.Int] {
			manualProtocol(f.decl, "only int arguments supported for protocol entries")
		}
		root.values[param] = t.fn.vars[param].name
	}
	p.expand(root, f)
	body := p.schedule(world, f.decl)
	if t.opts.Diagram {
		p.recordGraph()
	}
	t.entries = append(t.entries, root.name)
	return body
}

func (p *protocol) newProcess() *process {
	proc := &process{id: len(p.processes), channels: map[types.Object]*wire{}, values: map[types.Object]string{}}
	p.processes = append(p.processes, proc)
	return proc
}

func (p *protocol) expand(proc *process, f *funcDecl) {
	if p.active[f.obj] {
		manualProtocol(f.decl, "recursive spawn requires a manual progress model")
	}
	p.active[f.obj] = true
	if f.decl.Type.TypeParams != nil {
		p.unsupported(f.decl, "generic protocols are unsupported")
	}
	ast.Inspect(f.decl, func(n ast.Node) bool {
		if info := p.nodes[n]; info != nil && (info.LoopSpec != nil || len(info.Asserts) > 0 || len(info.StatementContracts) > 0 || (info.FuncContract != nil && proc.id != 0)) {
			p.unsupported(n, "only entry contracts are supported in concurrent code")
		}
		return true
	})
	p.statements(proc, f.decl.Body.List, false)
	delete(p.active, f.obj)
}

func (p *protocol) channel(proc *process, e ast.Expr) *wire {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if w := proc.channels[p.info.Uses[id]]; w != nil {
			return w
		}
	}
	p.unsupported(e, "channel must be a local make or a directed worker parameter")
	return nil
}

func (p *protocol) communication(proc *process, at ast.Node, ch ast.Expr, send bool, v string) {
	w := p.channel(proc, ch)
	owner, role := &w.reader, "receivers"
	if send {
		owner, role = &w.writer, "senders"
	}
	if *owner != nil && *owner != proc {
		p.unsupported(at, "multiple %s on channel %d", role, w.id)
	}
	*owner = proc
	proc.queue = append(proc.queue, operation{at: at, channel: w, send: send, value: v})
}

// Expressions are pure apart from receives, queued in Go evaluation order.
func (p *protocol) value(proc *process, e ast.Expr) string {
	e = ast.Unparen(e)
	if c := p.info.Types[e].Value; c != nil && c.Kind() == constant.Int {
		if constant.Sign(c) < 0 {
			return "(" + c.ExactString() + ")"
		}
		return c.ExactString()
	}
	switch n := e.(type) {
	case *ast.Ident:
		if v := proc.values[p.info.Uses[n]]; v != "" {
			return v
		}
	case *ast.UnaryExpr:
		if n.Op == token.ARROW {
			v := p.tmp("received")
			p.communication(proc, n, n.X, false, v)
			return v
		}
		if n.Op == token.SUB {
			return "(- " + p.value(proc, n.X) + ")"
		}
	case *ast.BinaryExpr:
		if n.Op == token.ADD || n.Op == token.SUB || n.Op == token.MUL {
			left := p.value(proc, n.X)
			return "(" + left + " " + n.Op.String() + " " + p.value(proc, n.Y) + ")"
		}
	}
	p.unsupported(e, "expected a local int expression or receive, no shared state or channel copies")
	return ""
}

func (p *protocol) spawn(parent *process, n *ast.GoStmt) {
	f := p.workers[p.calledFunc(n.Call)]
	if f == nil {
		p.unsupported(n, "go requires a named worker with channel parameters in the selected files")
		return
	}
	sig := f.obj.Type().(*types.Signature)
	if sig.Variadic() || sig.Results().Len() != 0 || sig.Params().Len() != len(n.Call.Args) {
		p.unsupported(n, "unsupported worker signature")
	}
	child := p.newProcess()
	child.name, child.parent, child.spawn = f.obj.Name(), parent, n
	seen := map[*wire]bool{}
	for i, arg := range n.Call.Args {
		param := sig.Params().At(i)
		if param.Type() == types.Typ[types.Int] {
			child.values[param] = p.value(parent, arg)
			continue
		}
		ch, ok := param.Type().(*types.Chan)
		if !ok || ch.Dir() == types.SendRecv || ch.Elem() != types.Typ[types.Int] {
			p.unsupported(arg, "worker needs directed int channels or int values")
		}
		w := p.channel(parent, arg)
		if seen[w] {
			p.unsupported(arg, "aliased channel arguments")
		}
		seen[w] = true
		child.channels[param] = w
	}
	parent.queue = append(parent.queue, operation{at: n, child: child})
	p.expanded[f.obj] = true
	p.expand(child, f)
}

func (p *protocol) statements(proc *process, list []ast.Stmt, inLoop bool) {
	for i, stmt := range list {
		p.budget--
		if p.budget < 0 {
			p.unsupported(stmt, "protocol expansion exceeds 2048 statements")
		}
		switch n := stmt.(type) {
		case *ast.GoStmt:
			if inLoop {
				p.unsupported(n, "go inside loop")
			}
			p.spawn(proc, n)
		case *ast.SendStmt:
			p.communication(proc, n, n.Chan, true, p.value(proc, n.Value))
		case *ast.ExprStmt:
			recv, ok := ast.Unparen(n.X).(*ast.UnaryExpr)
			if !ok || recv.Op != token.ARROW {
				p.unsupported(n, "expected a receive statement")
			}
			p.value(proc, n.X)
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE || len(n.Lhs) != len(n.Rhs) {
				p.unsupported(n, "protocol locals require fresh := bindings")
			}
			for j, rhs := range n.Rhs {
				id, ok := n.Lhs[j].(*ast.Ident)
				if !ok || p.info.Defs[id] == nil {
					p.unsupported(n, "expected a fresh local")
				}
				obj := p.info.Defs[id]
				if call, ok := rhs.(*ast.CallExpr); ok && p.info.Types[call.Fun].IsBuiltin() && types.ExprString(call.Fun) == "make" {
					ch, ok := obj.Type().(*types.Chan)
					if !ok || ch.Dir() != types.SendRecv || ch.Elem() != types.Typ[types.Int] || len(call.Args) != 1 || inLoop {
						p.unsupported(n, "only make(chan int) at outer level is supported")
					}
					w := &wire{id: len(p.wires), name: id.Name, origin: id, history: "(H.make ())"}
					p.wires = append(p.wires, w)
					proc.channels[obj] = w
				} else {
					v := p.value(proc, rhs)
					// Bind computed values once, even when reused by many sends.
					if _, err := strconv.Atoi(v); err != nil {
						local := p.tmp("local")
						proc.queue = append(proc.queue, operation{at: n, value: "let " + local + " = " + v + " in"})
						v = local
					}
					proc.values[obj] = v
				}
			}
		case *ast.ReturnStmt:
			if inLoop || i != len(list)-1 {
				p.unsupported(n, "early return in protocol")
			}
			if len(n.Results) > 0 {
				var results []string
				for _, e := range n.Results {
					results = append(results, p.value(proc, e))
				}
				p.result = "(" + strings.Join(results, ", ") + ")"
			}
		case *ast.ForStmt:
			if inLoop {
				p.unsupported(n, "nested protocol loop")
			}
			p.loop(proc, n)
		default:
			p.unsupported(stmt, "unsupported statement %T in finite protocol", stmt)
		}
	}
}

// Accept only a syntactically exact counting loop with a known trip count.
// Reject dynamic bounds rather than proving a truncated prefix.
func (p *protocol) loop(proc *process, n *ast.ForStmt) {
	init, a := n.Init.(*ast.AssignStmt)
	cond, b := n.Cond.(*ast.BinaryExpr)
	post, c := n.Post.(*ast.IncDecStmt)
	if !a || !b || !c || len(init.Lhs) != 1 || init.Tok != token.DEFINE || cond.Op != token.LSS || post.Tok != token.INC {
		p.unsupported(n, "expected for i := 0; i < constant; i++")
	}
	id, _ := init.Lhs[0].(*ast.Ident)
	test, _ := cond.X.(*ast.Ident)
	inc, _ := post.X.(*ast.Ident)
	index := p.info.Defs[id]
	if index == nil || p.info.Uses[test] != index || p.info.Uses[inc] != index || p.value(proc, init.Rhs[0]) != "0" {
		p.unsupported(n, "invalid protocol counter")
	}
	var bound string
	if v := p.info.Types[cond.Y].Value; v != nil {
		bound = v.ExactString()
	} else if id, ok := cond.Y.(*ast.Ident); ok {
		bound = proc.values[p.info.Uses[id]]
	}
	count, err := strconv.Atoi(bound)
	if err != nil || count < 1 || count > p.budget {
		p.unsupported(n, "protocol loop requires a positive static bound within expansion budget")
	}
	for i := 0; i < count; i++ {
		proc.values[index] = strconv.Itoa(i)
		p.statements(proc, n.Body.List, true)
	}
}

// Only queue heads can synchronize. With unique endpoints, enabled pairs
// are disjoint. A blocked head cannot be bypassed to manufacture readiness.
func (p *protocol) schedule(world string, at ast.Node) []string {
	var lines []string
	if len(p.wires) == 0 {
		p.unsupported(at, "no channel communication in protocol")
	}
	for _, w := range p.wires {
		if w.writer == nil && w.reader == nil {
			p.unsupported(w.origin, "unused channel %s needs distinct sender and receiver", w.name)
		}
	}
	for {
		var blocked *process
		progress := false
		for _, proc := range p.processes {
			if !proc.started || len(proc.queue) == 0 {
				continue
			}
			op := proc.queue[0]
			w := op.channel
			switch {
			case op.child != nil:
				op.child.started = true
			case w == nil:
				lines = append(lines, op.value)
			default:
				reader := w.reader
				if !op.send || reader == nil || reader == proc || !reader.started || len(reader.queue) == 0 || reader.queue[0].channel != w || reader.queue[0].send {
					if blocked == nil {
						blocked = proc
					}
					continue
				}
				recv := reader.queue[0]
				q := p.tmp("history")
				payload := p.tmp("payload")
				lines = append(lines,
					fmt.Sprintf("let %s = %s in", payload, op.value),
					fmt.Sprintf("let %s = %s P.transfer (P.link %s %d %d %d) %s", q, p.loc(op.at), world, w.id, proc.id, reader.id, w.history),
					fmt.Sprintf("  (P.start %s %d (P.Put %d %s)) (P.start %s %d (P.Get %d)) %s in", world, proc.id, w.id, payload, world, reader.id, w.id, payload),
					fmt.Sprintf("let %s = H.last %s in", recv.value, q),
					fmt.Sprintf("assert { %s %s = %s };", p.loc(recv.at), recv.value, payload))
				w.history = q
				w.exchanges++
				reader.queue = reader.queue[1:]
			}
			proc.queue = proc.queue[1:]
			progress = true
		}
		if !progress {
			if blocked != nil {
				p.unsupported(blocked.queue[0].at, "deadlock: %s", p.waitChain(blocked))
			}
			break
		}
	}
	return append(lines, p.result)
}
