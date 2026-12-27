package front

import (
	"go/ast"
	"go/token"
	specir "gpma/framework/gosl/ir"
	"strings"
)

func CollectRawBlocks(fset *token.FileSet, file *ast.File, filename string) []RawSpecBlock {
	var blocks []RawSpecBlock
	// Outermost blocks are function bodies, including package-level function
	// literals. Both the bodies and the comments occur in source order.
	var bodies []*ast.BlockStmt
	var interfaces []*ast.InterfaceType
	ast.Inspect(file, func(n ast.Node) bool {
		if iface, ok := n.(*ast.InterfaceType); ok {
			interfaces = append(interfaces, iface)
		}
		if body, ok := n.(*ast.BlockStmt); ok {
			bodies = append(bodies, body)
			return false
		}
		return true
	})

	for _, cg := range file.Comments {
		for _, c := range cg.List {
			if !isACSLComment(c.Text) {
				continue
			}

			for len(bodies) > 0 && bodies[0].End() <= c.Pos() {
				bodies = bodies[1:]
			}
			for len(interfaces) > 0 && interfaces[0].End() <= c.Pos() {
				interfaces = interfaces[1:]
			}
			blocks = append(blocks, RawSpecBlock{
				InFunction:  len(bodies) > 0 && bodies[0].Pos() < c.Pos(),
				InInterface: len(interfaces) > 0 && interfaces[0].Pos() < c.Pos(),
				Text:        c.Text,
				Start: specir.Position{
					File:   filename,
					Offset: fset.Position(c.Pos()).Offset,
					Line:   fset.Position(c.Pos()).Line,
					Column: fset.Position(c.Pos()).Column,
				},
				End: specir.Position{
					File:   filename,
					Offset: fset.Position(c.End()).Offset,
					Line:   fset.Position(c.End()).Line,
					Column: fset.Position(c.End()).Column,
				},
			})
		}
	}
	return blocks
}

// isACSLComment returns true if comment text is an ACSL block/line comment.
// Supports:
//
//	/*@ ... */
//	/* @ ... */
//	/*\n@\n ... */   (what gofmt may produce)
//	//@ ...
//	// @ ...
func isACSLComment(text string) bool {
	if strings.HasPrefix(text, "//") {
		i := 2
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		return i < len(text) && text[i] == '@'
	}

	if strings.HasPrefix(text, "/*") {
		// Go block comments produced by parser always include the closing "*/" in Text,
		// but we don't strictly require it for recognition.
		i := 2
		for i < len(text) {
			ch := text[i]
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
				i++
				continue
			}
			return ch == '@'
		}
	}

	return false
}
