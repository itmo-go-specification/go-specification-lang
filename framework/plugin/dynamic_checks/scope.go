package dynamicchecks

import (
	"go/ast"
	"strconv"
)

// findContractConverter locates the contract that owns snapshots and results.
func findContractConverter(conv exprConverter) *contractConverter {
	for {
		scope, ok := conv.(interface{ parentConverter() exprConverter })
		if !ok {
			contract, _ := conv.(*contractConverter)
			return contract
		}
		conv = scope.parentConverter()
	}
}

// All references to the bound variable share the same identifier.
func renameIfShadowed(bound *ast.Ident, body ast.Node, prefix string) {
	taken := make(map[string]bool)
	ast.Inspect(body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id != bound {
			taken[id.Name] = true
		}
		return true
	})
	for i := 1; taken[bound.Name]; i++ {
		bound.Name = prefix + strconv.Itoa(i)
	}
}
