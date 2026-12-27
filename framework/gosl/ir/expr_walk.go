package specir

type Visitor func(expr Expr) bool

func Walk(expr Expr, visitor Visitor) {
	if expr == nil || !visitor(expr) {
		return
	}

	switch e := expr.(type) {
	case *ExprSelector:
		Walk(e.Expr, visitor)
	case *ExprCast:
		Walk(e.Expr, visitor)
	case *ExprUnary:
		Walk(e.Expr, visitor)
	case *ExprBinary:
		Walk(e.Left, visitor)
		Walk(e.Right, visitor)
	case *ExprIndex:
		Walk(e.Base, visitor)
		Walk(e.Index, visitor)
	case *ExprSlice:
		Walk(e.Base, visitor)
		Walk(e.Low, visitor)
		Walk(e.High, visitor)
	case *ExprCall:
		for _, arg := range e.Args {
			Walk(arg, visitor)
		}
	case *ExprLet:
		Walk(e.Value, visitor)
		Walk(e.Body, visitor)
	case *ExprConditional:
		Walk(e.Cond, visitor)
		Walk(e.Then, visitor)
		Walk(e.Else, visitor)
	case *ExprSet:
		for _, element := range e.Elements {
			Walk(element, visitor)
		}
	case *ExprSetMembership:
		Walk(e.Element, visitor)
		Walk(e.Set, visitor)
	case *ExprSetSubset:
		Walk(e.Left, visitor)
		Walk(e.Right, visitor)
	case *ExprOld:
		Walk(e.Inner, visitor)
	case *ExprQuantifier:
		Walk(e.Body, visitor)
	case *ExprResult, *ExprExitStatus:
	case *ExprVar:
	case *ExprLiteral:
	default:
	}
}
