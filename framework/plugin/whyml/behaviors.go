package whyml

import (
	"fmt"
	"strings"

	specir "gpma/framework/gosl/ir"
)

// behaviorGoals checks coverage and disjointness under global preconditions.
// A behavior's own requires could exclude the inputs where two guards overlap.
func (t *translator) behaviorGoals(fn string, fc *specir.FuncContract, pre *specCtx, binders, guards []string) []string {
	var prefix string
	if len(binders) > 0 {
		prefix = "forall " + strings.Join(binders, ", ") + ". "
	}
	for _, r := range fc.Requires {
		prefix += t.pred(r.Expr, pre) + " -> "
	}

	var all []string
	byName := make(map[string]string)
	for i, b := range fc.Behaviors {
		if _, ok := byName[b.Name]; ok {
			t.specErrAt(b.Span.Start, "duplicate behavior %q", b.Name)
		}
		all = append(all, b.Name)
		guard := guards[i]
		if guard == "" {
			guard = "true"
		} else if len(b.Assumes) > 1 {
			guard = "(" + guard + ")"
		}
		byName[b.Name] = guard
	}

	var goals []string
	for _, clause := range fc.BehaviorClauses {
		names := clause.Names
		if len(names) == 0 {
			names = all
		}
		seen := make(map[string]bool)
		var selected []string
		for _, name := range names {
			guard, ok := byName[name]
			if !ok {
				t.specErrAt(clause.Span.Start, "unknown behavior %q", name)
			}
			if seen[name] {
				t.specErrAt(clause.Span.Start, "duplicate behavior %q in %s behaviors", name, clause.Kind)
			}
			seen[name] = true
			selected = append(selected, guard)
		}

		addGoal := func(label, formula string) {
			name := t.freshGlobal(fmt.Sprintf("%s_%s_%d", fn, clause.Kind, len(goals)+1))
			goals = append(goals, fmt.Sprintf("goal %s: %s [@expl:%s] %s%s",
				name, t.specLoc(clause.Span), label, prefix, formula))
		}
		switch clause.Kind {
		case specir.BehaviorComplete:
			coverage := "false"
			if len(selected) > 0 {
				coverage = "(" + strings.Join(selected, " \\/ ") + ")"
			}
			addGoal("complete behaviors", coverage)
		case specir.BehaviorDisjoint:
			for i, a := range selected {
				for j := i + 1; j < len(selected); j++ {
					label := "disjoint behaviors " + names[i] + " " + names[j]
					addGoal(label, "(not ("+a+" /\\ "+selected[j]+"))")
				}
			}
		default:
			t.specErrAt(clause.Span.Start, "unknown behavior clause %q", clause.Kind)
		}
	}
	return goals
}
