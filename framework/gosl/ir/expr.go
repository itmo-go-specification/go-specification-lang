package specir

type Expr interface {
	exprNode()
	GetSpan() Span
}

type BaseExpr struct {
	Span Span
}

func (b BaseExpr) GetSpan() Span { return b.Span }

type LiteralKind int

const (
	LitBool LiteralKind = iota
	LitInteger
	LitReal
	LitString
	LitFloat
	LitNull
)

// ExprLiteral - \true, \false, \null, numbers, strings
type ExprLiteral struct {
	BaseExpr
	Kind  LiteralKind
	Bool  bool
	Int   int64
	Real  float64
	Str   string
	Float float64
}

func (*ExprLiteral) exprNode() {}

// ExprVar — variable, identifier, function paramentrs, ...
type ExprVar struct {
	BaseExpr
	Name string
}

func (*ExprVar) exprNode() {}

// ExprSelector represents field selection (value.Field).
type ExprSelector struct {
	BaseExpr
	Expr  Expr
	Field string
}

func (*ExprSelector) exprNode() {}

// ExprCast represents an explicit conversion (type)term.
type ExprCast struct {
	BaseExpr
	Type TypeExpr
	Expr Expr
}

func (*ExprCast) exprNode() {}

// UnaryOp - unary-op ::= + | - | !
type UnaryOp int

const (
	UnaryPlus UnaryOp = iota
	UnaryMinus
	UnaryNot
)

type ExprUnary struct {
	BaseExpr
	Op   UnaryOp
	Expr Expr
}

func (*ExprUnary) exprNode() {}

// BinaryOp — ...
type BinaryOp int

const (
	OpAdd BinaryOp = iota // + 0
	OpSub                 // - 1
	OpMul                 // * 2
	OpDiv                 // / 3
	OpMod                 // % 4

	OpEq  // == 5
	OpNeq // != 6
	OpLe  // <= 7
	OpGe  // >= 8
	OpLt  // < 9
	OpGt  // > 10

	OpAnd     // && 11
	OpOr      // || 12
	OpXor     // ^^ 13
	OpImplies // ==> 14

	OpBitAnd // & 15
	OpBitOr  // | 16
	OpBitXor // ^ 17
	OpShl    // << 18
	OpShr    // >> 19
)

type ExprBinary struct {
	BaseExpr
	Op    BinaryOp
	Left  Expr
	Right Expr
}

func (*ExprBinary) exprNode() {}

// ExprIndex - array/slice element access: a[i].
// term ::= term [ term ]
type ExprIndex struct {
	BaseExpr
	Base  Expr
	Index Expr
}

func (*ExprIndex) exprNode() {}

type ExprSlice struct {
	BaseExpr
	Base Expr
	Low  Expr
	High Expr
}

func (*ExprSlice) exprNode() {}

// ExprCall - Ex: call (Count(a, n, v)).
// term ::= ident ( term (, term)* )   (* function application *)
// pred ::= ident ( term (, term)* )   (* predicate application *)
type ExprCall struct {
	BaseExpr
	Name string
	Args []Expr
}

func (*ExprCall) exprNode() {}

// ExprConditional - ternary operator (cond ? thenExpr : elseExpr).
// term ::= term ? term : term
// pred ::= term ? pred : pred | pred ? pred : pred
type ExprConditional struct {
	BaseExpr
	Cond Expr
	Then Expr
	Else Expr
}

func (*ExprConditional) exprNode() {}

// ExprLet binds Name to Value only within Body.
type ExprLet struct {
	BaseExpr
	Name        string
	Value       Expr
	Body        Expr
	IsPredicate bool
}

func (*ExprLet) exprNode() {}

// ExprSet is a finite set literal such as {1, 2, 3} or \empty.
type ExprSet struct {
	BaseExpr
	Elements []Expr
}

func (*ExprSet) exprNode() {}

// ExprSetMembership represents element \in set.
type ExprSetMembership struct {
	BaseExpr
	Element Expr
	Set     Expr
}

func (*ExprSetMembership) exprNode() {}

// ExprSetSubset represents \subset(left, right).
type ExprSetSubset struct {
	BaseExpr
	Left  Expr
	Right Expr
}

func (*ExprSetSubset) exprNode() {}

// ExprResult - \result or \result_N (for multi-return functions).
// Index 0 corresponds to \result (first / only return value).
// Index N corresponds to \result_N (the N-th return value, 0-based).
// term ::= \result | \result_N
type ExprResult struct {
	BaseExpr
	Index int
}

func (*ExprResult) exprNode() {}

// ExprExitStatus denotes the integer argument of os.Exit in an exits clause.
type ExprExitStatus struct{ BaseExpr }

func (*ExprExitStatus) exprNode() {}

// ExprOld — \old(expr)
// term ::= \old ( term )
// pred ::= \old ( pred )
type ExprOld struct {
	BaseExpr
	Inner Expr
}

func (*ExprOld) exprNode() {}

type QuantifierKind int

const (
	QuantifierForall QuantifierKind = iota
	QuantifierExists
)

type BoundVar struct {
	Name string
	Type TypeExpr
}

type ExprQuantifier struct {
	BaseExpr
	Kind QuantifierKind
	Vars []BoundVar
	Body Expr
}

func (*ExprQuantifier) exprNode() {}
