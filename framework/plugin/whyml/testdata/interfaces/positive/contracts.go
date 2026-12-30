package positive

type BoundedPicker interface {
	//@ requires nonnegative: input >= 0;
	//@ ensures value: output == \old(input) && \result == output;
	Pick(input int) (output int)
}

type BoundedFirst int
type BoundedSecond int

func (v BoundedFirst) Pick(arg int) int {
	out := arg
	arg++
	return out
}

/*@ requires limit: n <= 10; ensures own: \result >= 0; */
func (v BoundedSecond) Pick(n int) int { return n }

/*
@

	requires 0 <= n <= 10;
	ensures \result == n;
*/
func BoundedChoose(first bool, n int) int {
	var p BoundedPicker = BoundedFirst(0)
	if !first {
		p = BoundedSecond(0)
	}
	return p.Pick(n)
}

type NonpositivePicker interface {
	/*@ ensures result_bound: \result <= 10; */
	Pick(x int) int
	Special() int
}

func (v BoundedSecond) Special() int { return 0 }

/*@ requires 0 <= i <= 10; ensures \result <= 10; */
func Direct(i int) int { return BoundedSecond(0).Pick(i) }
