package front

import (
	acsl "gpma/framework/gosl/front/generated/grammar/acsl"
	specir "gpma/framework/gosl/ir"
)

func (b *ACSLBuilder) VisitAcsl_comment_statement_contract(ctx *acsl.Acsl_comment_statement_contractContext) interface{} {
	c := &specir.StatementContract{Span: b.blockSpan(ctx)}
	c.StartPos, c.EndPos = b.blockPositions(ctx)
	statement := ctx.Statement_contract()
	body := statement.Statement_contract_body()
	if statement.For() != nil {
		c.Unsupported = append(c.Unsupported, "for behavior selectors")
	}
	if len(body.AllCompleteness_clause()) != 0 {
		c.Unsupported = append(c.Unsupported, "complete/disjoint behaviors")
	}
	b.statementClauses(&c.StatementClauses, body.AllRequires_clause(), body.AllSimple_clause_stmt())
	for _, named := range body.AllNamed_behavior_stmt() {
		behavior := specir.StatementBehavior{Name: named.Id().GetText()}
		body := named.Behavior_body_stmt()
		for _, clause := range body.AllAssumes_clause() {
			behavior.Assumes = append(behavior.Assumes, b.Visit(clause).(specir.NamedPredicate))
		}
		b.statementClauses(&behavior.StatementClauses, body.AllRequires_clause(), body.AllSimple_clause_stmt())
		c.Behaviors = append(c.Behaviors, behavior)
	}
	b.Mod.StatementContracts = append(b.Mod.StatementContracts, c)
	return nil
}

func (b *ACSLBuilder) statementClauses(c *specir.StatementClauses, requires []acsl.IRequires_clauseContext, clauses []acsl.ISimple_clause_stmtContext) {
	for _, clause := range requires {
		c.Requires = append(c.Requires, b.Visit(clause).(specir.NamedPredicate))
	}
	for _, clause := range clauses {
		if abrupt := clause.Abrupt_clause_stmt(); abrupt != nil {
			var pred acsl.IPredContext
			var dest *[]specir.NamedPredicate
			switch {
			case abrupt.Breaks_clause() != nil:
				pred, dest = abrupt.Breaks_clause().Pred(), &c.Breaks
			case abrupt.Continues_clause() != nil:
				pred, dest = abrupt.Continues_clause().Pred(), &c.Continues
			case abrupt.Returns_clause() != nil:
				pred, dest = abrupt.Returns_clause().Pred(), &c.Returns
			}
			np := b.parseNamedPred(pred)
			np.StartPos, np.EndPos = b.blockPositions(abrupt)
			*dest = append(*dest, np)
			continue
		}
		if abrupt := clause.Simple_clause().Abrupt_clause(); abrupt != nil {
			c.Exits = append(c.Exits, b.exitClause(abrupt.Exits_clause()))
			continue
		}
		if ensures := clause.Simple_clause().Ensures_clause(); ensures != nil {
			c.Ensures = append(c.Ensures, b.Visit(ensures).(specir.NamedPredicate))
			continue
		}
		c.Unsupported = append(c.Unsupported, clause.GetText())
	}
}
