package bind

import (
	"fmt"
	"go/ast"
	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
	"sort"
)

func Bind(astData *data.ASTData, spec *specir.SpecModule) (*data.ASTData, error) {
	var nodes []ast.Node

	astData.Spec = spec

	ast.Inspect(astData.File, func(n ast.Node) bool {
		if n != nil {
			nodes = append(nodes, n)
		}
		return true
	})

	// Preserve parent-first AST order for identical spans, e.g. a declaration
	// statement and the declaration it wraps.
	sort.SliceStable(nodes, func(i, j int) bool {
		iPosition := astData.FileSet.Position(nodes[i].Pos())
		jPosition := astData.FileSet.Position(nodes[j].Pos())
		if iPosition.Offset == jPosition.Offset {
			iEnd := astData.FileSet.Position(nodes[i].End())
			jEnd := astData.FileSet.Position(nodes[j].End())
			return iEnd.Offset > jEnd.Offset
		}
		return iPosition.Offset < jPosition.Offset
	})

	// match function contracts
	for _, specSection := range spec.FuncContracts {
		nearestNode, _ := sort.Find(len(nodes), func(i int) int {
			iPosition := astData.FileSet.Position(nodes[i].Pos())
			return specSection.EndPos.Offset - iPosition.Offset
		})

		if nearestNode == len(nodes) {
			return nil, fmt.Errorf("not matched node for spec at %s:%d", specSection.StartPos.File, specSection.StartPos.Line)
		}

		if funcDecl, ok := nodes[nearestNode].(*ast.FuncDecl); ok {
			astData.GetNodeInfo(funcDecl).FuncContract = specSection
		} else {
			return nil, fmt.Errorf("matched node for spec at %s:%d is not a function", specSection.StartPos.File, specSection.StartPos.Line)
		}
	}

	// match loop specs
	for _, specSection := range spec.LoopSpecs {
		nearestNode, _ := sort.Find(len(nodes), func(i int) int {
			iPosition := astData.FileSet.Position(nodes[i].Pos())
			return specSection.Span.End - iPosition.Offset
		})

		if nearestNode == len(nodes) {
			return nil, fmt.Errorf("not matched node for spec at %s:%d", specSection.StartPos.File, specSection.StartPos.Line)
		}

		node := nodes[nearestNode]
		// a loop annotation may precede a labeled loop: `/*@ ... */ L: for ...`
		if labeled, ok := node.(*ast.LabeledStmt); ok {
			node = labeled.Stmt
		}
		switch loop := node.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			astData.GetNodeInfo(loop).LoopSpec = specSection
		default:
			return nil, fmt.Errorf("matched node for spec at %s:%d is not a loop", specSection.StartPos.File, specSection.StartPos.Line)
		}
	}

	for _, assertSection := range spec.Asserts {
		nearestNode, _ := sort.Find(len(nodes), func(i int) int {
			iPosition := astData.FileSet.Position(nodes[i].Pos())
			return assertSection.Span.End - iPosition.Offset
		})

		if nearestNode == len(nodes) {
			return nil, fmt.Errorf("not matched node for spec at %s:%d", assertSection.StartPos.File, assertSection.StartPos.Line)
		}

		stmt := nodes[nearestNode]
		_, exists := astData.NodeInfo[stmt]
		if !exists {
			astData.NodeInfo[stmt] = data.NewAdditionalInfo()
		}
		astData.NodeInfo[stmt].Asserts = append(astData.NodeInfo[stmt].Asserts, assertSection)
	}

	for _, contract := range spec.StatementContracts {
		nearestNode, _ := sort.Find(len(nodes), func(i int) int {
			return contract.Span.End - astData.FileSet.Position(nodes[i].Pos()).Offset
		})
		if nearestNode == len(nodes) {
			return nil, fmt.Errorf("not matched node for statement contract at %s:%d", contract.StartPos.File, contract.StartPos.Line)
		}
		stmt, ok := nodes[nearestNode].(ast.Stmt)
		if !ok {
			return nil, fmt.Errorf("matched node for statement contract at %s:%d is not a statement", contract.StartPos.File, contract.StartPos.Line)
		}
		info := astData.GetNodeInfo(stmt)
		info.StatementContracts = append(info.StatementContracts, contract)
	}

	return astData, nil
}
