package front

import (
	acsl "gpma/framework/gosl/front/generated/grammar/acsl"
	specir "gpma/framework/gosl/ir"

	"github.com/antlr4-go/antlr/v4"
)

func (b *ACSLBuilder) VisitNull_term(ctx *acsl.Null_termContext) interface{} {
	return &specir.ExprLiteral{
		BaseExpr: specir.BaseExpr{Span: b.blockSpan(ctx)},
		Kind:     specir.LitNull,
	}
}

func (b *ACSLBuilder) VisitLength_term(ctx *acsl.Length_termContext) interface{} {
	return b.memoryCall(ctx, ctx.One_label(), b.termToExpr(ctx.Term()))
}

func (b *ACSLBuilder) VisitValid_pred(ctx *acsl.Valid_predContext) interface{} {
	return b.memoryCall(ctx, ctx.One_label(), b.tsetToExpr(ctx.Location_address().Tset()))
}

func (b *ACSLBuilder) VisitValid_read_pred(ctx *acsl.Valid_read_predContext) interface{} {
	return b.memoryCall(ctx, ctx.One_label(), b.tsetToExpr(ctx.Location_address().Tset()))
}

func (b *ACSLBuilder) VisitInitialized_pred(ctx *acsl.Initialized_predContext) interface{} {
	return b.memoryCall(ctx, ctx.One_label(), b.tsetToExpr(ctx.Location_address().Tset()))
}

func (b *ACSLBuilder) VisitSeparated_pred(ctx *acsl.Separated_predContext) interface{} {
	args := []specir.Expr{b.tsetToExpr(ctx.Location_address().Tset())}
	for _, addr := range ctx.Location_addresses().AllLocation_address() {
		args = append(args, b.tsetToExpr(addr.Tset()))
	}
	return b.memoryCall(ctx, nil, args...)
}

func (b *ACSLBuilder) memoryCall(ctx antlr.ParserRuleContext, label acsl.IOne_labelContext, args ...specir.Expr) specir.Expr {
	base := specir.BaseExpr{Span: b.blockSpan(ctx)}
	call := &specir.ExprCall{BaseExpr: base, Name: ctx.GetStart().GetText(), Args: args}
	if label == nil || label.Label_id().GetText() == "Here" {
		return call
	}
	switch label.Label_id().GetText() {
	case "Pre", "Old":
		return &specir.ExprOld{BaseExpr: base, Inner: call}
	default:
		return &specir.ExprVar{BaseExpr: base, Name: ctx.GetText()}
	}
}
