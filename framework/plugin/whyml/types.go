package whyml

import (
	"fmt"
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

func isString(typ types.Type) bool {
	basic, ok := typ.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

const stringPrelude = `  use seq.Seq as Bytes
  type go_octet = < range 0 255 >
  val go_string_equal (left right: Bytes.seq go_octet) : bool
    ensures { result <-> left = right }
  val function go_byte_at (text: Bytes.seq go_octet) (idx: int) : int
    requires { 0 <= idx < Bytes.length text }
    ensures { result = go_octet'int (Bytes.get text idx) }
`

func (t *translator) stringLit(value string) string {
	t.usesStrings = true
	var literal strings.Builder
	for _, octet := range []byte(value) {
		fmt.Fprintf(&literal, "(Bytes.cons (%d:go_octet) ", octet)
	}
	literal.WriteString("(Bytes.empty : Bytes.seq go_octet)")
	literal.WriteString(strings.Repeat(")", len(value)))
	return literal.String()
}

func lengthFunc(typ types.Type) string {
	if mapType(typ) != nil {
		return "GoMap.length"
	}
	if isString(typ) {
		return "Bytes.length"
	}
	if _, ok := sliceElem(typ); ok {
		return "length"
	}
	return ""
}

func sliceElem(typ types.Type) (types.Type, bool) {
	s, ok := typ.Underlying().(*types.Slice)
	if !ok {
		return nil, false
	}
	return s.Elem(), true
}

// whyType maps a Go type to a WhyML type.
func (t *translator) whyType(typ types.Type, at ast.Node) string {
	if isInteger(typ) {
		return "int"
	}
	if isBool(typ) {
		return "bool"
	}
	if isString(typ) {
		t.usesStrings = true
		return "(Bytes.seq go_octet)"
	}
	if elem, ok := sliceElem(typ); ok {
		if mapType(elem) != nil {
			t.unsupported(at, "slices of maps are not supported")
		}
		t.usesSlices = true
		return "(array " + t.whyType(elem, at) + ")"
	}
	if m := mapType(typ); m != nil {
		for _, part := range []types.Type{m.Key(), m.Elem()} {
			if !isInteger(part) && !isBool(part) && !isString(part) {
				t.unsupported(at, "map keys and values must be integers, booleans or strings, got %s", typ)
			}
		}
		t.usesMaps = true
		return "(GoMap.t " + t.whyType(m.Key(), at) + " " + t.whyType(m.Elem(), at) + ")"
	}
	if _, ok := typ.Underlying().(*types.Array); ok {
		t.unsupported(at, "Go arrays are values (copied on assignment) and are not supported; use a slice")
	}
	t.unsupported(at, "type %s is not supported", typ)
	return ""
}

// zeroValue is the WhyML expression for the zero value of a Go type.
func (t *translator) zeroValue(typ types.Type, at ast.Node) string {
	if mapType(typ) != nil {
		return t.mapCreate(typ, at, true, pexpr{s: "0"}).s
	}
	if isInteger(typ) {
		return "0"
	}
	if isBool(typ) {
		return "false"
	}
	if isString(typ) {
		return t.stringLit("")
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
