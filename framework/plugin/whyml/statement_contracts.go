package whyml

import (
	"go/ast"
	"go/token"
	"maps"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// The control-flow targets already in scope when a statement is entered
// are precisely those whose break/continue leave that statement abruptly.
type statementContractState struct {
	clauses     *specir.StatementClauses
	scope       *scope
	entryLabel  string
	guard       string
	targetDepth int
	breaks      []string
	continues   []string
}

func (t *translator) withStatementContracts(stmt ast.Stmt, translate func() []string) []string {
	info := t.astData.TryGetNodeInfo(stmt)
	if info == nil || len(info.StatementContracts) == 0 {
		return translate()
	}
	fs := t.fn
	start := len(fs.statementContracts)
	checks := len(fs.exitChecks)
	defer func() {
		fs.statementContracts = fs.statementContracts[:start]
		fs.exitChecks = fs.exitChecks[:checks]
	}()
	entryScope := &scope{parent: fs.scope.parent, names: maps.Clone(fs.scope.names)}
	var out []string
	for _, contract := range info.StatementContracts {
		label := t.tmp("Stmt")
		out = append(out, "label "+label+" in")
		add := func(clauses *specir.StatementClauses, assumes []specir.NamedPredicate) {
			if len(clauses.Unsupported) > 0 {
				t.unsupported(stmt, "unsupported statement contract clauses: %s", strings.Join(clauses.Unsupported, ", "))
			}
			state := statementContractState{
				clauses: clauses, scope: entryScope, entryLabel: label,
				targetDepth: len(fs.targets),
			}
			pre := &specCtx{scope: entryScope}
			var guards []string
			for _, assume := range assumes {
				guards = append(guards, t.pred(assume.Expr, pre))
			}
			if len(guards) != 0 {
				state.guard = "((" + strings.Join(guards, " /\\ ") + ") at " + label + ")"
			}
			out = append(out, t.statementAssertions("requires", clauses.Requires, pre, state.guard)...)
			// Check every clause even if the statement has no matching exit.
			exit := &specCtx{scope: entryScope, oldLabel: label}
			state.breaks = t.statementAssertions("breaks", clauses.Breaks, exit, state.guard)
			state.continues = t.statementAssertions("continues", clauses.Continues, exit, state.guard)
			if len(clauses.Exits) != 0 {
				c := &specCtx{scope: entryScope, oldLabel: label, exitStatus: t.exitStatus()}
				fs.exitChecks = append(fs.exitChecks, t.statementAssertions("exits", clauses.Exits, c, state.guard)...)
			}
			// Actual return values are only available at each return site.
			exit.post, exit.results, exit.resTypes = true, fs.resultNames, fs.resTypes
			for _, p := range clauses.Returns {
				t.pred(p.Expr, exit)
			}
			fs.statementContracts = append(fs.statementContracts, state)
		}
		add(&contract.StatementClauses, nil)
		for i := range contract.Behaviors {
			behavior := &contract.Behaviors[i]
			add(&behavior.StatementClauses, behavior.Assumes)
		}
	}
	out = append(out, translate()...)
	for _, state := range fs.statementContracts[start:] {
		c := &specCtx{scope: state.scope, oldLabel: state.entryLabel}
		out = append(out, t.statementAssertions("ensures", state.clauses.Ensures, c, state.guard)...)
	}
	return out
}

func (t *translator) statementAssertions(kind string, predicates []specir.NamedPredicate, c *specCtx, guard string) []string {
	var out []string
	for _, p := range predicates {
		out = append(out, "assert { "+t.contractClause(kind, "", guard, p, c)+" };")
	}
	return out
}

func (t *translator) statementExitChecks(kind token.Token, targetIndex int, results []string) []string {
	var out []string
	states := t.fn.statementContracts
	for i := len(states) - 1; i >= 0; i-- {
		state := states[i]
		if targetIndex >= state.targetDepth {
			continue // the target belongs to the annotated statement
		}
		switch kind {
		case token.BREAK:
			out = append(out, state.breaks...)
		case token.CONTINUE:
			out = append(out, state.continues...)
		case token.RETURN:
			c := &specCtx{scope: state.scope, oldLabel: state.entryLabel, post: true, results: results, resTypes: t.fn.resTypes}
			out = append(out, t.statementAssertions("returns", state.clauses.Returns, c, state.guard)...)
		}
	}
	return out
}

func (t *translator) hasReturnChecks() bool {
	for _, state := range t.fn.statementContracts {
		if len(state.clauses.Returns) != 0 {
			return true
		}
	}
	return false
}

// returnWithChecks evaluates return expressions exactly once, including
// multi-valued calls. Named results are assigned before the checks run.
func (t *translator) returnWithChecks(s *ast.ReturnStmt) []string {
	fs := t.fn
	var out, values []string
	t.checkOrder(s.Results...)
	switch {
	case len(s.Results) == 0:
		for _, result := range fs.results {
			values = append(values, result.name)
		}
	case len(s.Results) == 1 && len(fs.resTypes) > 1:
		values = t.destructure(s.Results[0], len(fs.resTypes), &out)
	default:
		for _, expr := range s.Results {
			value := t.expr(expr).s
			tmp := t.tmp("r")
			out = append(out, "let "+tmp+" = "+value+" in")
			values = append(values, tmp)
		}
	}
	if len(s.Results) != 0 {
		for i, result := range fs.results {
			out = append(out, result.name+" <- "+values[i]+";")
		}
	}
	out = append(out, t.statementExitChecks(token.RETURN, -1, values)...)
	out = append(out, "(return "+tupleOf(values)+");")
	return beginEnd(out)
}
