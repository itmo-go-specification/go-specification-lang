package specir

import (
	"encoding/json"
	"testing"
)

func TestCastJSONRoundTrip(t *testing.T) {
	original := NamedPredicate{Expr: &ExprCast{
		Type: TypeExpr{Kind: TypeCustom, Name: "int32"},
		Expr: &ExprVar{Name: "x"},
	}}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded NamedPredicate
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if got := Format(decoded.Expr); got != "((int32)x)" {
		t.Fatalf("unexpected decoded cast: %s", got)
	}
}
