package whyml

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

// isInteger reports whether a Go type is an integer type. All Go integer
// types (int, int8, ..., uint64, uintptr, byte, rune) are translated to the
// unbounded WhyML type int: overflow is not modelled yet.
func isInteger(typ types.Type) bool {
	b, ok := typ.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}

func floatModule(typ types.Type) string {
	basic, ok := typ.Underlying().(*types.Basic)
	if ok {
		switch basic.Kind() {
		case types.Float32:
			return "F32"
		case types.Float64, types.UntypedFloat:
			return "F64"
		}
	}
	return ""
}

func (t *translator) useFloat(module string) {
	if module == "F32" {
		t.usesFloat32 = true
	} else {
		t.usesFloat64 = true
	}
}

func floatValue(module string, number constant.Value) float64 {
	if module == "F32" {
		value, _ := constant.Float32Val(number)
		return float64(value)
	}
	value, _ := constant.Float64Val(number)
	return value
}

func (t *translator) floatLit(module string, value float64) string {
	t.useFloat(module)
	if value == 0 {
		return module + ".zeroF"
	}
	if value < 0 {
		return "(" + module + ".neg " + t.floatLit(module, -value) + ")"
	}
	return "(" + strconv.FormatFloat(value, 'x', -1, 64) + ":" + module + ".t)"
}

const infinityPrelude = `  let function go_inf (sign: int) : F64.t =
    let inf = F64.div F64.RNE (0x1p+00:F64.t) F64.zeroF in
    if sign < 0 then F64.neg inf else inf
  let predicate go_is_inf (value: F64.t) (sign: int) =
    F64.is_infinite value && (sign = 0 || (sign < 0 && F64.is_negative value) || (sign > 0 && F64.is_positive value))
`

const floatConversionPrelude = `  use ieee_float.FloatConverter as FC
  val function go_float32 (value: F64.t) : F32.t
    ensures { result = FC.to_float32 F32.RNE value }
  val function go_float64 (value: F32.t) : F64.t
    ensures { result = FC.to_float64 F64.RNE value }
`

func (t *translator) convertFloat(to, from string, value pexpr) pexpr {
	if to == from {
		return value
	}
	t.usesFloat32, t.usesFloat64, t.usesFloatConversion = true, true, true
	if to == "F32" {
		return t.apply("go_float32", "", value)
	}
	return t.apply("go_float64", "", value)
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
	if module := floatModule(typ); module != "" {
		t.useFloat(module)
		return module + ".t"
	}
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
	if module := floatModule(typ); module != "" {
		return t.floatLit(module, 0)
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
