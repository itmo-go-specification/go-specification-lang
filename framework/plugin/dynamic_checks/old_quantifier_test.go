package dynamicchecks

import (
	"testing"

	specir "gpma/framework/gosl/ir"
)

func TestCollectOldLiftsQuantifiedIndexToContainer(t *testing.T) {
	inner := &specir.ExprIndex{
		Base:  &specir.ExprVar{Name: "a"},
		Index: &specir.ExprVar{Name: "i"},
	}
	conv := newContractConverter()
	conv.CollectOld(&specir.ExprQuantifier{
		Vars: []specir.BoundVar{{Name: "i"}},
		Body: &specir.ExprOld{Inner: inner},
	})

	infos := conv.GetOldVars()
	if len(infos) != 1 {
		t.Fatalf("expected one snapshot, got %d", len(infos))
	}
	target, ok := infos[0].expr.(*specir.ExprVar)
	if !ok || target.Name != "a" || !infos[0].indexed {
		t.Fatalf("expected indexed snapshot of a, got %#v", infos[0])
	}
}
