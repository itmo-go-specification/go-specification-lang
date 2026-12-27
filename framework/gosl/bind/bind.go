package bind

import (
	"fmt"
	"go/ast"
	"go/token"
	"gpma/framework/data"
	specir "gpma/framework/gosl/ir"
	"sort"
)

func Bind(astData *data.ASTData, spec *specir.SpecModule) (*data.ASTData, error) {
	var nodes []ast.Node

	astData.Spec = spec
	astData.InterfaceContracts = make(map[*ast.Field][]*specir.FuncContract)

	methods := make(map[*ast.Field]*ast.InterfaceType)
	var interfaces []*ast.InterfaceType
	for _, decl := range astData.File.Decls {
		group, ok := decl.(*ast.GenDecl)
		if !ok || group.Tok != token.TYPE {
			continue
		}
		for _, raw := range group.Specs {
			ts := raw.(*ast.TypeSpec)
			if iface, ok := ts.Type.(*ast.InterfaceType); ok && ts.TypeParams == nil {
				for _, field := range iface.Methods.List {
					if _, ok := field.Type.(*ast.FuncType); ok {
						methods[field] = iface
					}
				}
			}
		}
	}

	ast.Inspect(astData.File, func(n ast.Node) bool {
		if iface, ok := n.(*ast.InterfaceType); ok {
			interfaces = append(interfaces, iface)
		}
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

	// Match contracts to function declarations or explicit interface methods.
bindContracts:
	for _, specSection := range spec.FuncContracts {
		var owner *ast.InterfaceType
		for _, iface := range interfaces {
			if astData.FileSet.Position(iface.Pos()).Offset < specSection.Span.Start &&
				specSection.Span.End < astData.FileSet.Position(iface.End()).Offset {
				owner = iface
			}
		}
		nearestNode, _ := sort.Find(len(nodes), func(i int) int {
			iPosition := astData.FileSet.Position(nodes[i].Pos())
			return specSection.EndPos.Offset - iPosition.Offset
		})

		if owner != nil {
			for nearestNode < len(nodes) {
				switch node := nodes[nearestNode].(type) {
				case *ast.Comment, *ast.CommentGroup:
					nearestNode++
					continue
				case *ast.Field:
					if methods[node] == owner {
						astData.InterfaceContracts[node] = append(astData.InterfaceContracts[node], specSection)
						continue bindContracts
					}
				}
				break
			}
			return nil, fmt.Errorf("matched node for spec at %s:%d is not a function or a declared interface method", specSection.StartPos.File, specSection.StartPos.Line)
		}
		if nearestNode == len(nodes) {
			return nil, fmt.Errorf("not matched node for spec at %s:%d", specSection.StartPos.File, specSection.StartPos.Line)
		}

		if node, ok := nodes[nearestNode].(*ast.FuncDecl); ok {
			astData.GetNodeInfo(node).FuncContract = specSection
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

	if err := bindAsserts(astData, spec.Asserts); err != nil {
		return nil, err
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

// An assertion belongs to the next statement in the same list, or to the
// list owner when it follows the last statement. Only gaps between statements
// are eligible, so a nested block cannot lose an assertion to its parent.
func bindAsserts(astData *data.ASTData, asserts []*specir.AssertSpec) error {
	if len(asserts) == 0 {
		return nil
	}

	type gap struct {
		start, end token.Pos
		target     ast.Stmt
	}
	var gaps []gap
	addList := func(owner ast.Stmt, start, end token.Pos, list []ast.Stmt) {
		for _, stmt := range list {
			gaps = append(gaps, gap{start, stmt.Pos(), stmt})
			start = stmt.End()
		}
		gaps = append(gaps, gap{start, end, owner})
	}

	ast.PreorderStack(astData.File, nil, func(node ast.Node, stack []ast.Node) bool {
		block, ok := node.(*ast.BlockStmt)
		if !ok {
			return true
		}
		// In switch and select, each clause has its own statement list.
		switch stack[len(stack)-1].(type) {
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			for i, stmt := range block.List {
				end := block.Rbrace
				if i+1 < len(block.List) {
					end = block.List[i+1].Pos()
				}
				switch clause := stmt.(type) {
				case *ast.CaseClause:
					addList(clause, clause.Colon, end, clause.Body)
				case *ast.CommClause:
					addList(clause, clause.Colon, end, clause.Body)
				}
			}
		default:
			addList(block, block.Lbrace, block.Rbrace, block.List)
		}
		return true
	})

	sort.Slice(gaps, func(i, j int) bool { return gaps[i].end < gaps[j].end })
	file := astData.FileSet.File(astData.File.Pos())
	for _, a := range asserts {
		end := file.Pos(a.Span.End)
		i := sort.Search(len(gaps), func(i int) bool { return gaps[i].end >= end })
		if i == len(gaps) || file.Pos(a.Span.Start) < gaps[i].start {
			return fmt.Errorf("not matched node for spec at %s:%d", a.StartPos.File, a.StartPos.Line)
		}
		info := astData.GetNodeInfo(gaps[i].target)
		info.Asserts = append(info.Asserts, a)
	}
	return nil
}
