package specir

import (
	"fmt"
	"strings"
)

// Format renders an expression in a fully parenthesized ACSL-like syntax.
// It is meant for diagnostics and tests: every binary/unary node is wrapped in
// parentheses, so the tree structure (operator precedence) is explicit.
func Format(e Expr) string {
	var sb strings.Builder
	formatExpr(&sb, e)
	return sb.String()
}

func formatExpr(sb *strings.Builder, e Expr) {
	switch t := e.(type) {
	case nil:
		sb.WriteString("<nil>")
	case *ExprLiteral:
		switch t.Kind {
		case LitBool:
			if t.Bool {
				sb.WriteString(`\true`)
			} else {
				sb.WriteString(`\false`)
			}
		case LitInteger:
			fmt.Fprintf(sb, "%d", t.Int)
		case LitReal:
			fmt.Fprintf(sb, "%g", t.Real)
		case LitFloat:
			fmt.Fprintf(sb, "%g", t.Float)
		case LitString:
			fmt.Fprintf(sb, "%q", t.Str)
		case LitNull:
			sb.WriteString("\\null")
		}
	case *ExprVar:
		sb.WriteString(t.Name)
	case *ExprSelector:
		formatExpr(sb, t.Expr)
		sb.WriteString(".")
		sb.WriteString(t.Field)
	case *ExprCast:
		sb.WriteString("((" + t.Type.String() + ")")
		formatExpr(sb, t.Expr)
		sb.WriteString(")")
	case *ExprUnary:
		sb.WriteString("(")
		sb.WriteString(t.Op.String())
		formatExpr(sb, t.Expr)
		sb.WriteString(")")
	case *ExprBinary:
		sb.WriteString("(")
		formatExpr(sb, t.Left)
		sb.WriteString(" " + t.Op.String() + " ")
		formatExpr(sb, t.Right)
		sb.WriteString(")")
	case *ExprIndex:
		formatExpr(sb, t.Base)
		sb.WriteString("[")
		formatExpr(sb, t.Index)
		sb.WriteString("]")
	case *ExprSlice:
		formatExpr(sb, t.Base)
		sb.WriteString("[")
		if t.Low != nil {
			formatExpr(sb, t.Low)
		}
		sb.WriteString(":")
		if t.High != nil {
			formatExpr(sb, t.High)
		}
		sb.WriteString("]")
	case *ExprCall:
		sb.WriteString(t.Name)
		sb.WriteString("(")
		for i, a := range t.Args {
			if i > 0 {
				sb.WriteString(", ")
			}
			formatExpr(sb, a)
		}
		sb.WriteString(")")
	case *ExprLet:
		sb.WriteString(`(\let ` + t.Name + " = ")
		formatExpr(sb, t.Value)
		sb.WriteString("; ")
		formatExpr(sb, t.Body)
		sb.WriteString(")")
	case *ExprConditional:
		sb.WriteString("(")
		formatExpr(sb, t.Cond)
		sb.WriteString(" ? ")
		formatExpr(sb, t.Then)
		sb.WriteString(" : ")
		formatExpr(sb, t.Else)
		sb.WriteString(")")
	case *ExprExitStatus:
		sb.WriteString(`\exit_status`)
	case *ExprResult:
		if t.Index == 0 {
			sb.WriteString(`\result`)
		} else {
			fmt.Fprintf(sb, `\result_%d`, t.Index)
		}
	case *ExprOld:
		sb.WriteString(`\old(`)
		formatExpr(sb, t.Inner)
		sb.WriteString(")")
	case *ExprQuantifier:
		if t.Kind == QuantifierForall {
			sb.WriteString(`(\forall `)
		} else {
			sb.WriteString(`(\exists `)
		}
		for i, v := range t.Vars {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(v.Type.String() + " " + v.Name)
		}
		sb.WriteString("; ")
		formatExpr(sb, t.Body)
		sb.WriteString(")")
	default:
		fmt.Fprintf(sb, "<%T>", e)
	}
}

func (op UnaryOp) String() string {
	switch op {
	case UnaryPlus:
		return "+"
	case UnaryMinus:
		return "-"
	case UnaryNot:
		return "!"
	default:
		return "?"
	}
}

func (op BinaryOp) String() string {
	switch op {
	case OpAdd:
		return "+"
	case OpSub:
		return "-"
	case OpMul:
		return "*"
	case OpDiv:
		return "/"
	case OpMod:
		return "%"
	case OpEq:
		return "=="
	case OpNeq:
		return "!="
	case OpLe:
		return "<="
	case OpGe:
		return ">="
	case OpLt:
		return "<"
	case OpGt:
		return ">"
	case OpAnd:
		return "&&"
	case OpOr:
		return "||"
	case OpXor:
		return "^^"
	case OpImplies:
		return "==>"
	case OpBitAnd:
		return "&"
	case OpBitOr:
		return "|"
	case OpBitXor:
		return "^"
	case OpShl:
		return "<<"
	case OpShr:
		return ">>"
	default:
		return "?"
	}
}

func (t TypeExpr) String() string {
	switch t.Kind {
	case TypeBoolean:
		return "boolean"
	case TypeInteger:
		return "integer"
	case TypeReal:
		return "real"
	default:
		return t.Name
	}
}
