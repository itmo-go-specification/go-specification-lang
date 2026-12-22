package dynamicchecks

import (
	"go/ast"
	"testing"

	specir "gpma/framework/gosl/ir"
)

func TestOldIndexReusesSnapshotAcrossClauses(t *testing.T) {
	conv := newContractConverter()
	var indices []*specir.ExprIndex
	for _, name := range []string{"a", "b"} {
		index := &specir.ExprIndex{
			Base:  &specir.ExprVar{Name: name},
			Index: &specir.ExprOld{Inner: &specir.ExprVar{Name: "i"}},
		}
		conv.CollectOld(index)
		indices = append(indices, index)
	}

	snapshots := conv.GetOldVars()
	if len(snapshots) != 1 || snapshots[0].name != "__old_i" {
		t.Fatalf("expected a single __old_i snapshot, got %v", snapshots)
	}
	snapshots[0].isDeclared = true
	for _, index := range indices {
		got := conv.Convert(index).(*ast.IndexExpr)
		if id, ok := got.Index.(*ast.Ident); !ok || id.Name != "__old_i" {
			t.Fatalf("expected index __old_i, got %#v", got.Index)
		}
	}
}
