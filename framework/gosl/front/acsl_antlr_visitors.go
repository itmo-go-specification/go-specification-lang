package front

import (
	acsl "gpma/framework/gosl/front/generated/grammar/acsl"
	specir "gpma/framework/gosl/ir"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	log "github.com/sirupsen/logrus"
)

func (b *ACSLBuilder) VisitAcsl_comment(ctx *acsl.Acsl_commentContext) interface{} {
	if contract := ctx.Acsl_comment_contract(); contract != nil {
		return b.Visit(contract)
	}
	return b.Visit(ctx.Acsl_body_comment())
}

func (b *ACSLBuilder) VisitAcsl_body_comment(ctx *acsl.Acsl_body_commentContext) interface{} {
	switch {
	case ctx.Acsl_comment_logic_defs() != nil:
		log.Debug("logic defs\n")
		return b.Visit(ctx.Acsl_comment_logic_defs())

	case ctx.Acsl_comment_loop_annot() != nil:
		return b.Visit(ctx.Acsl_comment_loop_annot())

	case ctx.Acsl_comment_assertion() != nil:
		return b.Visit(ctx.Acsl_comment_assertion())

	case ctx.Acsl_comment_statement_contract() != nil:
		return b.Visit(ctx.Acsl_comment_statement_contract())

	default:
		return nil
	}
}

func (b *ACSLBuilder) parseNamedPred(p acsl.IPredContext) specir.NamedPredicate {
	log.Debugf("parseNamedPred text:%s, type:%T", p.GetText(), p)
	// default without label
	np := specir.NamedPredicate{
		Label: "",
		Expr:  nil,
		Span:  b.blockSpan(p), // TODO
	}
	if p == nil {
		return np
	}

	// syntactic naming: "bound: <pred>"
	if sn, ok := p.(*acsl.Syntactic_naming_predContext); ok {
		// label can be String_ or Id(). Grammar dependent
		if sn.String_() != nil {
			np.Label = sn.String_().GetText()
		} else if sn.Id() != nil {
			np.Label = sn.Id().GetText()
		}
		np.Expr = b.predToExpr(sn.Pred())
		return np
	}
	log.Debugln("parseNamedPred: Simple")
	// Simple pred
	np.Expr = b.predToExpr(p)
	return np
}

// assigns_clause -> LocationSet
func (b *ACSLBuilder) VisitAssigns_clause(ctx *acsl.Assigns_clauseContext) interface{} {
	if ctx == nil {
		return specir.LocationSet{}
	}
	log.Debug("VisitAssigns_clause text:", ctx.GetText())
	txt := ctx.GetText()

	// \nothing
	if strings.Contains(txt, `\nothing`) {
		return specir.LocationSet{Kind: specir.LocSetNothing, Specified: true}
	}

	// collecting identifiers. TODO
	vars := collectIdentifiers(ctx)
	if len(vars) == 0 {
		// fallback
		return specir.LocationSet{Kind: specir.LocSetVars, Specified: true, Vars: []string{txt}}
	}
	return specir.LocationSet{Kind: specir.LocSetVars, Specified: true, Vars: unique(vars)}
}

// subtree walk and collecting Identifier tokens TODO
func collectIdentifiers(t antlr.Tree) []string {
	var out []string
	var walk func(n antlr.Tree)
	walk = func(n antlr.Tree) {
		if n == nil {
			return
		}
		if tn, ok := n.(antlr.TerminalNode); ok {
			sym := tn.GetSymbol()
			if sym != nil && sym.GetTokenType() == acsl.ACSLParserIdentifier {
				out = append(out, sym.GetText())
			}
		}
		for i := 0; i < n.GetChildCount(); i++ {
			walk(n.GetChild(i))
		}
	}
	walk(t)
	return out
}

func unique(xs []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if _, ok := seen[x]; ok {
			continue
		}
		seen[x] = struct{}{}
		out = append(out, x)
	}
	return out
}

// specir.Expr
func (b *ACSLBuilder) predToExpr(p acsl.IPredContext) specir.Expr {
	log.Debugf("predToExpr text:%s, type:%T\n", p.GetText(), p)
	if p == nil {
		return nil
	}

	v := b.Visit(p)
	if e, ok := v.(specir.Expr); ok {
		return e
	}
	if np, ok := v.(specir.NamedPredicate); ok {
		// returning NamedPredicate
		return np.Expr
	}
	// fallback
	log.Debug("predToExpr fallback")
	return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(p)}, Name: p.GetText()}
}

// VisitSyntactic_naming_pred handles "label: pred" inside predicate position.
// It delegates to parseNamedPred so the label is preserved in the returned NamedPredicate.
func (b *ACSLBuilder) VisitSyntactic_naming_pred(ctx *acsl.Syntactic_naming_predContext) interface{} {
	log.Debugf("VisitSyntactic_naming_pred text:%s\n", ctx.GetText())
	return b.parseNamedPred(ctx)
}

func (b *ACSLBuilder) VisitLogical_true_pred(ctx *acsl.Logical_true_predContext) interface{} {
	log.Debug("VisitLogical_true_pred text:", ctx.GetText())
	return &specir.ExprLiteral{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Kind:     specir.LitBool,
		Bool:     true,
	}
}

func (b *ACSLBuilder) VisitLogical_false_pred(ctx *acsl.Logical_false_predContext) interface{} {
	log.Debug("VisitLogical_false_pred text:", ctx.GetText())
	return &specir.ExprLiteral{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Kind:     specir.LitBool,
		Bool:     false,
	}
}

func (b *ACSLBuilder) VisitVariable_pred(ctx *acsl.Variable_predContext) interface{} {
	name, _ := polyIDName(ctx.Poly_id())
	return &specir.ExprVar{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Name:     name,
	}
}

// binary op
func (b *ACSLBuilder) VisitBinary_op_term(ctx *acsl.Binary_op_termContext) interface{} {
	log.Debug("VisitBinary_op_term text:", ctx.GetText())
	left := b.termToExpr(ctx.Term(0))
	right := b.termToExpr(ctx.Term(1))

	opText := ctx.GetOp().GetText()
	op := relOpToBinary(opText)

	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       op,
		Left:     left,
		Right:    right,
	}
}

// a <= b, a == b, ...
func (b *ACSLBuilder) VisitComparison_pred(ctx *acsl.Comparison_predContext) interface{} {
	log.Debug("VisitComparison_pred text:", ctx.GetText())
	//Term (Rel_op Term)+
	terms := ctx.AllTerm()
	ops := ctx.AllRel_op()
	if len(terms) < 2 || len(ops) != len(terms)-1 {
		return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Name: ctx.GetText()}
	}

	span := specir.BaseExpr{Span: b.blockSpan(ctx)}
	exprs := make([]specir.Expr, len(terms))
	for i, t := range terms {
		exprs[i] = b.termToExpr(t)
	}

	var result specir.Expr
	for i, op := range ops {
		cmp := &specir.ExprBinary{
			BaseExpr: span,
			Op:       relOpToBinary(op.GetText()),
			Left:     exprs[i],
			Right:    exprs[i+1],
		}
		if result == nil {
			result = cmp
			continue
		}
		result = &specir.ExprBinary{
			BaseExpr: span,
			Op:       specir.OpAnd,
			Left:     result,
			Right:    cmp,
		}
	}
	return result
}

func relOpToBinary(s string) specir.BinaryOp {
	switch s {
	case "+":
		return specir.OpAdd
	case "-":
		return specir.OpSub
	case "*":
		return specir.OpMul
	case "/":
		return specir.OpDiv
	case "%":
		return specir.OpMod
	case "==":
		return specir.OpEq
	case "!=":
		return specir.OpNeq
	case "<=":
		return specir.OpLe
	case ">=":
		return specir.OpGe
	case "<":
		return specir.OpLt
	case ">":
		return specir.OpGt
	case "&&":
		return specir.OpAnd
	case "||":
		return specir.OpOr
	case "^^":
		return specir.OpXor
	case "==>":
		return specir.OpImplies
	case "&":
		return specir.OpBitAnd
	case "|":
		return specir.OpBitOr
	case "^":
		return specir.OpBitXor
	case "<<":
		return specir.OpShl
	case ">>":
		return specir.OpShr
	default:
		log.Warnf("relOpToBinary: unknown operator %q, defaulting to OpEq", s)
		return specir.OpEq
	}
}

// && / ||
func (b *ACSLBuilder) VisitConjunction_pred(ctx *acsl.Conjunction_predContext) interface{} {
	log.Debug("VisitConjunction_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpAnd,
		Left:     b.predToExpr(ps[0]),
		Right:    b.predToExpr(ps[1]),
	}
}

func (b *ACSLBuilder) VisitDisjunction_pred(ctx *acsl.Disjunction_predContext) interface{} {
	log.Debug("VisitDisjunction_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpOr,
		Left:     b.predToExpr(ps[0]),
		Right:    b.predToExpr(ps[1]),
	}
}

// pred ^^ pred
func (b *ACSLBuilder) VisitExclusive_or_pred(ctx *acsl.Exclusive_or_predContext) interface{} {
	log.Debug("VisitExclusive_or_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpXor,
		Left:     b.predToExpr(ps[0]),
		Right:    b.predToExpr(ps[1]),
	}
}

func (b *ACSLBuilder) VisitPredicate_comparison_pred(ctx *acsl.Predicate_comparison_predContext) interface{} {
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       relOpToBinary(ctx.GetOp().GetText()),
		Left:     b.predToExpr(ps[0]),
		Right:    b.predToExpr(ps[1]),
	}
}

// pred ==> pred
func (b *ACSLBuilder) VisitImplication_pred(ctx *acsl.Implication_predContext) interface{} {
	log.Debug("VisitImplication_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpImplies,
		Left:     b.predToExpr(ps[0]),
		Right:    b.predToExpr(ps[1]),
	}
}

// pred <==> pred
func (b *ACSLBuilder) VisitEquivalence_pred(ctx *acsl.Equivalence_predContext) interface{} {
	log.Debug("VisitEquivalence_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) < 2 {
		return b.predToExpr(ctx.Pred(0))
	}
	// Represent A <==> B as (A ==> B) && (B ==> A)
	left := b.predToExpr(ps[0])
	right := b.predToExpr(ps[1])
	fwd := &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpImplies,
		Left:     left,
		Right:    right,
	}
	bwd := &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpImplies,
		Left:     right,
		Right:    left,
	}
	return &specir.ExprBinary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.OpAnd,
		Left:     fwd,
		Right:    bwd,
	}
}

// pred: cond ? p1 : p2
func (b *ACSLBuilder) VisitTernary_condition_pred(ctx *acsl.Ternary_condition_predContext) interface{} {
	log.Debug("VisitTernary_condition_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) != 3 {
		return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Name: ctx.GetText()}
	}

	cond := b.predToExpr(ps[0])
	thenE := b.predToExpr(ps[1])
	elseE := b.predToExpr(ps[2])
	return &specir.ExprConditional{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Cond:     cond,
		Then:     thenE,
		Else:     elseE,
	}
}

// pred: term ? p1 : p2
func (b *ACSLBuilder) VisitTernary_condition_term_pred(ctx *acsl.Ternary_condition_term_predContext) interface{} {
	log.Debug("VisitTernary_condition_term_pred text:", ctx.GetText())
	ps := ctx.AllPred()
	if len(ps) != 2 {
		return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Name: ctx.GetText()}
	}
	return &specir.ExprConditional{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Cond:     b.termToExpr(ctx.Term()),
		Then:     b.predToExpr(ps[0]),
		Else:     b.predToExpr(ps[1]),
	}
}

func (b *ACSLBuilder) VisitLocal_binding_pred(ctx *acsl.Local_binding_predContext) interface{} {
	let := ctx.Let_pred()
	return &specir.ExprLet{
		BaseExpr:    specir.BaseExpr{Span: b.blockSpan(ctx)},
		Name:        let.Id().GetText(),
		Value:       b.predToExpr(let.Pred(0)),
		Body:        b.predToExpr(let.Pred(1)),
		IsPredicate: true,
	}
}

func (b *ACSLBuilder) VisitLocal_binding_term(ctx *acsl.Local_binding_termContext) interface{} {
	return &specir.ExprLet{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Name:     ctx.Id().GetText(),
		Value:    b.termToExpr(ctx.Term(0)),
		Body:     b.termToExpr(ctx.Term(1)),
	}
}

// a boolean term used as a predicate
func (b *ACSLBuilder) VisitTerm_pred(ctx *acsl.Term_predContext) interface{} {
	log.Debug("VisitTerm_pred text:", ctx.GetText())
	return b.termToExpr(ctx.Term())
}

// \old(pred)
func (b *ACSLBuilder) VisitOld_pred(ctx *acsl.Old_predContext) interface{} {
	log.Debug("VisitOld_pred text:", ctx.GetText())
	inner := b.predToExpr(ctx.Pred())
	return &specir.ExprOld{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Inner:    inner,
	}
}

// terms
func (b *ACSLBuilder) termToExpr(t acsl.ITermContext) specir.Expr {
	if t == nil {
		return nil
	}
	v := b.Visit(t)
	if e, ok := v.(specir.Expr); ok {
		return e
	}
	return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(t)}, Name: t.GetText()}
}

func (b *ACSLBuilder) tsetToExpr(set acsl.ITsetContext) specir.Expr {
	if set == nil {
		return nil
	}
	if expr, ok := b.Visit(set).(specir.Expr); ok {
		return expr
	}
	return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(set)}, Name: set.GetText()}
}

func (b *ACSLBuilder) VisitTset_term(ctx *acsl.Tset_termContext) interface{} {
	return b.termToExpr(ctx.Term())
}

func (b *ACSLBuilder) VisitTset_empty(ctx *acsl.Tset_emptyContext) interface{} {
	return &specir.ExprSet{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}}
}

func (b *ACSLBuilder) VisitTset_set(ctx *acsl.Tset_setContext) interface{} {
	elements := make([]specir.Expr, 0, len(ctx.AllTset()))
	for _, element := range ctx.AllTset() {
		elements = append(elements, b.tsetToExpr(element))
	}
	return &specir.ExprSet{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Elements: elements,
	}
}

func (b *ACSLBuilder) VisitSet_membership_pred(ctx *acsl.Set_membership_predContext) interface{} {
	return &specir.ExprSetMembership{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Element:  b.termToExpr(ctx.Term()),
		Set:      b.tsetToExpr(ctx.Tset()),
	}
}

func (b *ACSLBuilder) VisitSet_inclusion_pred(ctx *acsl.Set_inclusion_predContext) interface{} {
	sets := ctx.AllTset()
	if len(sets) != 2 {
		return nil
	}
	return &specir.ExprSetSubset{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Left:     b.tsetToExpr(sets[0]),
		Right:    b.tsetToExpr(sets[1]),
	}
}

func (b *ACSLBuilder) VisitInternal_term(ctx *acsl.Internal_termContext) interface{} {
	log.Debug("VisitInternal_term text:", ctx.GetText())
	// "id" / literal / ...
	return b.VisitChildren(ctx)
}

func (b *ACSLBuilder) VisitVariable_term(ctx *acsl.Variable_termContext) interface{} {
	log.Debug("VisitVariable_term text:", ctx.GetText())
	return &specir.ExprVar{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Name: ctx.GetText()}
}

func (b *ACSLBuilder) VisitParentheses_term(ctx *acsl.Parentheses_termContext) interface{} {
	log.Debug("VisitParentheses_term text:", ctx.GetText())
	return b.termToExpr(ctx.Term())
}

func (b *ACSLBuilder) VisitCast_term(ctx *acsl.Cast_termContext) interface{} {
	return &specir.ExprCast{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Type:     b.typeExprFromContext(ctx.Type_expr()),
		Expr:     b.termToExpr(ctx.Term()),
	}
}

// a[i]
func (b *ACSLBuilder) VisitArray_access_term(ctx *acsl.Array_access_termContext) interface{} {
	log.Debug("VisitArray_access_term text:", ctx.GetText())
	return &specir.ExprIndex{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Base:     b.termToExpr(ctx.Term(0)),
		Index:    b.termToExpr(ctx.Term(1)),
	}
}

func (b *ACSLBuilder) VisitSlice_term(ctx *acsl.Slice_termContext) interface{} {
	return &specir.ExprSlice{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Base:     b.termToExpr(ctx.Term(0)),
		Low:      b.termToExpr(ctx.GetLow()),
		High:     b.termToExpr(ctx.GetHigh()),
	}
}

// term: t ? t1 : t2
func (b *ACSLBuilder) VisitTernary_cond_term(ctx *acsl.Ternary_cond_termContext) interface{} {
	log.Debug("VisitTernary_cond_term text:", ctx.GetText())
	return &specir.ExprConditional{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Cond:     b.termToExpr(ctx.Term(0)),
		Then:     b.termToExpr(ctx.Term(1)),
		Else:     b.termToExpr(ctx.Term(2)),
	}
}

// term: (pred) ? t1 : t2
func (b *ACSLBuilder) VisitPred_cond_term(ctx *acsl.Pred_cond_termContext) interface{} {
	log.Debug("VisitPred_cond_term text:", ctx.GetText())
	return &specir.ExprConditional{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Cond:     b.predToExpr(ctx.Pred()),
		Then:     b.termToExpr(ctx.Term(0)),
		Else:     b.termToExpr(ctx.Term(1)),
	}
}

func polyIDName(poly acsl.IPoly_idContext) (string, bool) {
	if poly == nil {
		return "", false
	}
	idTok := poly.Identifier()
	if idTok == nil {
		return "", false
	}
	name := idTok.GetText()
	if name == "" {
		return "", false
	}
	return name, true
}

func (b *ACSLBuilder) VisitFunc_application_term(ctx *acsl.Func_application_termContext) interface{} {
	log.Debugln("VisitFunc_application_term text:", ctx.GetText())

	name := ""
	if n, ok := polyIDName(ctx.Poly_id()); ok {
		name = n
	}

	return b.buildCallExpr(ctx, name, ctx.AllTerm())
}

func (b *ACSLBuilder) VisitPredicate_application_pred(ctx *acsl.Predicate_application_predContext) interface{} {
	log.Debugln("VisitPredicate_application_pred text:", ctx.GetText())

	name := ""
	if ctx.Ident() != nil {
		name = ctx.Ident().GetText()
	}

	return b.buildCallExpr(ctx, name, ctx.AllTerm())
}

func (b *ACSLBuilder) buildCallExpr(spanCtx antlr.ParserRuleContext, name string, terms []acsl.ITermContext) specir.Expr {
	args := make([]specir.Expr, 0, len(terms))

	for _, t := range terms {
		args = append(args, b.termToExpr(t))
	}

	return &specir.ExprCall{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(spanCtx)},
		Name:     name,
		Args:     args,
	}
}

func (b *ACSLBuilder) VisitOld_term(ctx *acsl.Old_termContext) interface{} {
	log.Debug("VisitOld_term text:", ctx.GetText())
	inner := b.termToExpr(ctx.Term())
	return &specir.ExprOld{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Inner:    inner,
	}
}

func (b *ACSLBuilder) VisitAt_term(ctx *acsl.At_termContext) interface{} {
	inner := b.termToExpr(ctx.Term())
	switch ctx.Label_id().GetText() {
	case "Here":
		return inner
	case "Pre":
		return &specir.ExprOld{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Inner:    inner,
		}
	default:
		return &specir.ExprVar{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Name:     ctx.GetText(),
		}
	}
}

func (b *ACSLBuilder) VisitExit_status_term(ctx *acsl.Exit_status_termContext) interface{} {
	return &specir.ExprExitStatus{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}}
}

func (b *ACSLBuilder) VisitResult_term(ctx *acsl.Result_termContext) interface{} {
	log.Debug("VisitResult_term text:", ctx.GetText())
	return &specir.ExprResult{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Index: 0}
}

// VisitResult_n_term handles \result_N — indexed result for multi-return functions.
// \result_0 is equivalent to \result (first return value).
func (b *ACSLBuilder) VisitResult_n_term(ctx *acsl.Result_n_termContext) interface{} {
	log.Debug("VisitResult_n_term text:", ctx.GetText())
	idx := 0
	if tok := ctx.Constant(); tok != nil {
		if n, err := strconv.Atoi(tok.GetText()); err == nil {
			idx = n
		}
	}
	return &specir.ExprResult{BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)}, Index: idx}
}

func (b *ACSLBuilder) VisitStructure_field_access_term(ctx *acsl.Structure_field_access_termContext) interface{} {
	return &specir.ExprSelector{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Expr:     b.termToExpr(ctx.Term()),
		Field:    ctx.Id().GetText(),
	}
}

func (b *ACSLBuilder) VisitParentheses_pred(ctx *acsl.Parentheses_predContext) interface{} {
	log.Debug("VisitParentheses_pred text:", ctx.GetText())
	return b.predToExpr(ctx.Pred())
}

func (b *ACSLBuilder) VisitUnary_op_term(ctx *acsl.Unary_op_termContext) interface{} {
	log.Debugf("VisitUnary_op_term text:%s, type:%T\n", ctx.GetText(), ctx.Term())
	opCtx := ctx.Unary_op()
	inner := b.termToExpr(ctx.Term())

	var op specir.UnaryOp

	switch opCtx.GetText() {
	case "!":
		op = specir.UnaryNot

	case "-":
		op = specir.UnaryMinus

	case "+":
		op = specir.UnaryPlus

	default:
		// fallback
		return &specir.ExprVar{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Name:     ctx.GetText(),
		}
	}

	return &specir.ExprUnary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       op,
		Expr:     inner,
	}
}

func (b *ACSLBuilder) VisitLiteral_term(ctx *acsl.Literal_termContext) interface{} {
	if ctx == nil {
		return nil
	}

	lit := ctx.Literal()

	log.Debugf("VisitLiteral_term text:%s, type:%T\n", ctx.GetText(), lit)
	if lit == nil {
		// fallback
		return &specir.ExprVar{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Name:     ctx.GetText(),
		}
	}

	switch x := lit.(type) {

	case *acsl.True_constantContext:
		return &specir.ExprLiteral{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Kind:     specir.LitBool,
			Bool:     true,
		}

	case *acsl.False_constantContext:
		return &specir.ExprLiteral{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Kind:     specir.LitBool,
			Bool:     false,
		}

	case *acsl.String_constantContext:
		raw := ""
		if s := x.String_(); s != nil {
			raw = s.GetText()
		} else {
			raw = x.GetText()
		}

		// removing ".."
		unq, err := strconv.Unquote(raw)
		if err != nil {
			unq = raw // fallback
		}

		return &specir.ExprLiteral{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Kind:     specir.LitString,
			Str:      unq,
		}

	case *acsl.Trivial_constantContext:
		// Constant()
		raw := ""
		if c := x.Constant(); c != nil {
			raw = c.GetText()
		} else {
			raw = x.GetText()
		}

		// int (base=0)
		if i, err := strconv.ParseInt(raw, 0, 64); err == nil {
			return &specir.ExprLiteral{
				BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
				Kind:     specir.LitInteger,
				Int:      i,
			}
		}

		// float
		if f, err := strconv.ParseFloat(raw, 64); err == nil {
			return &specir.ExprLiteral{
				BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
				Kind:     specir.LitFloat,
				Float:    f,
			}
		}

		// fallback
		return &specir.ExprVar{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Name:     raw,
		}

	default:
		// TODO: extra literals
		return &specir.ExprVar{
			BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
			Name:     lit.(antlr.ParserRuleContext).GetText(),
		}
	}
}

func (b *ACSLBuilder) VisitNegation_pred(ctx *acsl.Negation_predContext) interface{} {
	return &specir.ExprUnary{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Op:       specir.UnaryNot,
		Expr:     b.predToExpr(ctx.Pred()),
	}
}

func (b *ACSLBuilder) VisitUniversal_quantification_pred(ctx *acsl.Universal_quantification_predContext) interface{} {
	return &specir.ExprQuantifier{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Kind:     specir.QuantifierForall,
		Vars:     b.bindersToVars(ctx.Binders()),
		Body:     b.predToExpr(ctx.Pred()),
	}
}

func (b *ACSLBuilder) VisitExistential_quantification_pred(ctx *acsl.Existential_quantification_predContext) interface{} {
	log.Debug("VisitExistential_quantification_pred")

	return &specir.ExprQuantifier{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Kind:     specir.QuantifierExists,
		Vars:     b.bindersToVars(ctx.Binders()),
		Body:     b.predToExpr(ctx.Pred()),
	}
}

func (b *ACSLBuilder) bindersToVars(ctx acsl.IBindersContext) []specir.BoundVar {

	if ctx == nil {
		return nil
	}

	var out []specir.BoundVar

	for _, binderCtx := range ctx.AllBinder() {
		ty := b.typeExprFromContext(binderCtx.Type_expr())
		for _, vctx := range binderCtx.AllVariable_ident() {
			out = append(out, specir.BoundVar{
				Name: b.variableIdentName(vctx),
				Type: ty,
			})
		}
	}

	return out
}

func (b *ACSLBuilder) typeExprFromContext(ctx acsl.IType_exprContext) specir.TypeExpr {
	if ctx == nil {
		return specir.TypeExpr{}
	}

	switch ctx.GetText() {
	case "boolean":
		return specir.TypeExpr{Kind: specir.TypeBoolean}
	case "integer":
		return specir.TypeExpr{Kind: specir.TypeInteger}
	case "real":
		return specir.TypeExpr{Kind: specir.TypeReal}
	default:
		return specir.TypeExpr{Kind: specir.TypeCustom, Name: ctx.GetText()}
	}
}

func (b *ACSLBuilder) variableIdentName(ctx acsl.IVariable_identContext) string {
	if ctx == nil {
		return ""
	}
	ids := collectIdentifiers(ctx)
	if len(ids) > 0 {
		return ids[0]
	}
	return ctx.GetText()
}
