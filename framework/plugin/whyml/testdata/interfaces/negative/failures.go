package negative

type Picker interface {
	Pick(x int) int
}

type Replace int

/*@ requires positive: x > 0; ensures replaced: \result == x; */
func (r Replace) Pick(x int) int { return x }

/*@ requires allowed: b > 0; ensures wrong: \result == a; */
func WrongResult(a, b int) int {
	var p Picker = Replace(a)
	return p.Pick(b)
}

func BadArgument() int {
	var p Picker = Replace(1)
	return p.Pick(0)
}

func NilCall() int {
	var p Picker
	return p.Pick(1)
}

func WrongType() int {
	var v any = Replace(1)
	return v.(int)
}
