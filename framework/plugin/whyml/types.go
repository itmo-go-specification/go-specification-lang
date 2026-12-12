package whyml

import (
	"go/ast"
	"go/types"
	"strings"
)

// isInteger reports whether a Go type is an integer type. All Go integer
// types (int, int8, ..., uint64, uintptr, byte, rune) are translated to the
// unbounded WhyML type int: overflow is not modelled yet.
func isInteger(typ types.Type) bool {
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}

func isBool(typ types.Type) bool {
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsBoolean != 0
}

func sliceElem(typ types.Type) (types.Type, bool) {
	s, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return nil, false
	}
	return s.Elem(), true
}

// whyType maps a Go type to a WhyML type. Only integers, booleans and slices
// of those are supported.
func (t *translator) whyType(typ types.Type, at ast.Node) string {
	if isInteger(typ) {
		return "int"
	}
	if isBool(typ) {
		return "bool"
	}
	if elem, ok := sliceElem(typ); ok {
		t.usesSlices = true
		return "(array " + t.whyType(elem, at) + ")"
	}
	if _, ok := typ.Underlying().(*types.Array); ok {
		t.unsupported(at, "Go arrays are values (copied on assignment) and are not supported; use a slice")
	}
	t.unsupported(at, "type %s is not supported", typ)
	return ""
}

// zeroValue is the WhyML expression for the zero value of a Go type.
func (t *translator) zeroValue(typ types.Type, at ast.Node) string {
	if isInteger(typ) {
		return "0"
	}
	if isBool(typ) {
		return "false"
	}
	if _, ok := sliceElem(typ); ok {
		// A nil slice has length 0.
		return "(Array.empty () : " + t.whyType(typ, at) + ")"
	}
	t.unsupported(at, "zero value of type %s is not supported", typ)
	return ""
}

// intLit renders an integer literal; negative literals are parenthesized.
func intLit(v string) string {
	if strings.HasPrefix(v, "-") {
		return "(" + v + ")"
	}
	return v
}
