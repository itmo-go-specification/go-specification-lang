package specir

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFuncContractJSONRoundTripBehaviorClauses(t *testing.T) {
	original := FuncContract{BehaviorClauses: []BehaviorClause{
		{Kind: BehaviorComplete, Span: Span{Start: 10, End: 29}},
		{Kind: BehaviorDisjoint, Names: []string{"left", "right"}, Span: Span{Start: 30, End: 61}},
	}}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded FuncContract
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.BehaviorClauses, original.BehaviorClauses) {
		t.Fatalf("behavior clauses were not preserved: %+v", decoded.BehaviorClauses)
	}
}

func TestLetJSONRoundTrip(t *testing.T) {
	expr := &ExprLet{
		Name: "ok", IsPredicate: true,
		Value: &ExprBinary{
			Op: OpEq,
			Left: &ExprLet{
				Name:  "x",
				Value: &ExprLiteral{Kind: LitInteger, Int: 2},
				Body:  &ExprVar{Name: "x"},
			},
			Right: &ExprLiteral{Kind: LitInteger, Int: 2},
		},
		Body: &ExprVar{Name: "ok"},
	}
	original := FuncContract{Requires: []NamedPredicate{{Expr: expr}}}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded FuncContract
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Requires) != 1 || !reflect.DeepEqual(decoded.Requires[0].Expr, expr) {
		t.Fatalf("local binding was not preserved: %#v", decoded.Requires)
	}
}

func TestFuncContractJSONRoundTripBehaviors(t *testing.T) {
	original := FuncContract{Behaviors: []Behavior{{
		Name: "positive",
		Assumes: []NamedPredicate{{
			Expr: &ExprBinary{
				Op:    OpGt,
				Left:  &ExprVar{Name: "x"},
				Right: &ExprLiteral{Kind: LitInteger, Int: 0},
			},
		}},
	}}}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}

	var decoded FuncContract
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Behaviors) != 1 || decoded.Behaviors[0].Name != "positive" {
		t.Fatalf("behavior was not preserved: %#v", decoded.Behaviors)
	}
	if _, ok := decoded.Behaviors[0].Assumes[0].Expr.(*ExprBinary); !ok {
		t.Fatalf("behavior assumption has unexpected type %T", decoded.Behaviors[0].Assumes[0].Expr)
	}
}
