package specir

// NamedPredicate — предикат с синтаксическим именем (bound:, count:).
// ensures bound: 0 <= \result <= n;
// Label: "bound"
// Expr: "0 <= \result <= n"

type NamedPredicate struct {
	Label    string
	Expr     Expr
	Span     Span
	StartPos Position // position of the clause keyword (requires/ensures) in the source file
	EndPos   Position // end position of the clause (after the trailing semicolon)
}

// LocationSetKind — location
type LocationSetKind int

const (
	LocSetNothing LocationSetKind = iota // \nothing
	LocSetVars                           // assigns x, y;
	// TODO: assignes a[0...n-1], etc.
)

// LocationSet - assigns / loop assigns
type LocationSet struct {
	Kind LocationSetKind
	// Specified distinguishes an explicit assigns clause from the zero value
	// used when a contract has no assigns clause at all.
	Specified bool `json:"specified,omitempty"`

	// if Kind == LocSetNothing then Vars is empty. Ex: \nothinf
	// Vars используется, если Kind == LocSetVars
	Vars []string // if Kind == LocSetVars. Ex: assigns i, counted;
}

// Behavior is a named function-contract case guarded by its assumes clauses.
type Behavior struct {
	Name     string   `json:"name"`
	Span     Span     `json:"span,omitempty"`
	StartPos Position `json:"startPos,omitempty"`
	EndPos   Position `json:"endPos,omitempty"`

	Assumes  []NamedPredicate `json:"assumes,omitempty"`
	Requires []NamedPredicate `json:"requires,omitempty"`
	Ensures  []NamedPredicate `json:"ensures,omitempty"`
	Exits    []NamedPredicate `json:"exits,omitempty"`
	Assigns  LocationSet      `json:"assigns"`
}

type BehaviorClauseKind string

const (
	BehaviorComplete BehaviorClauseKind = "complete"
	BehaviorDisjoint BehaviorClauseKind = "disjoint"
)

// BehaviorClause applies to all named behaviors when Names is empty.
type BehaviorClause struct {
	Kind  BehaviorClauseKind `json:"kind"`
	Names []string           `json:"names,omitempty"`
	Span  Span               `json:"span"`
}

// ===== GOSL (ACSL) Contract type =====
// requires valid: \valid_read(a + (0..n-1));
// ensures bound: 0 <= \result <= n;
// ensures count: \result == Count(a, n, v);
type FuncContract struct {
	// Func name from source go ast
	FuncName string

	// funtion receiver. RecvTypeName = "" if func f(...)
	RecvTypeName string

	// Positions
	Span     Span
	StartPos Position
	EndPos   Position

	Requires        []NamedPredicate
	Ensures         []NamedPredicate
	Exits           []NamedPredicate
	Behaviors       []Behavior
	BehaviorClauses []BehaviorClause

	// assigns locations. Ex: assigns \nothing;
	Assigns LocationSet
}

// StatementClauses describe the different ways of leaving an annotated statement.
type StatementClauses struct {
	Requires    []NamedPredicate `json:"requires,omitempty"`
	Ensures     []NamedPredicate `json:"ensures,omitempty"`
	Exits       []NamedPredicate `json:"exits,omitempty"`
	Breaks      []NamedPredicate `json:"breaks,omitempty"`
	Continues   []NamedPredicate `json:"continues,omitempty"`
	Returns     []NamedPredicate `json:"returns,omitempty"`
	Unsupported []string         `json:"unsupported,omitempty"`
}

type StatementBehavior struct {
	Name    string           `json:"name"`
	Assumes []NamedPredicate `json:"assumes,omitempty"`
	StatementClauses
}

type StatementContract struct {
	Span     Span
	StartPos Position
	EndPos   Position
	StatementClauses
	Behaviors []StatementBehavior `json:"behaviors,omitempty"`
}

// ===== GOSL (ACSL) Loop invariant type =====
// loop invariant / loop assigns / loop variant
// loop invariant bound: 0 <= i <= n;
// loop invariant count: counted == Count(a, i, v);
type LoopSpec struct {
	Span     Span
	StartPos Position
	EndPos   Position

	// Optional: parent function name
	ParentFuncName string

	Invariants []NamedPredicate
	// loop assigns ...;
	Assigns LocationSet
	// loop variant term;
	Variant Expr
}

type AssertSpec struct {
	Span     Span
	StartPos Position
	EndPos   Position

	// assertion predicate
	Assertion NamedPredicate
}
