package success

const threshold = 0.1

/*@
  ensures inside: \result <==> (low <= value && value <= high);
*/

func InRange(value, low, high float64) bool {
	return value >= low && value <= high
}

/*@
  ensures small: \result <==> (0 < value && value < threshold);
*/

func SmallPositive(value float64) bool {
	return value > 0 && value < 0.1
}

/*@
  requires ordered: left == left && right == right;
  ensures minimum: \result <= left && \result <= right;
  ensures input: \result == left || \result == right;
*/

func MinFloat64(left, right float64) float64 {
	if left < right {
		return left
	}
	return right
}

/*@
  requires ordered: left == left && right == right;
  ensures maximum: \result >= left && \result >= right;
  ensures input: \result == left || \result == right;
*/

func MaxFloat64(left, right float64) float64 {
	if left > right {
		return left
	}
	return right
}

/*@
  ensures unordered: \result <==> !(value == value);
*/

func IsNaN(value float64) bool {
	return value != value
}

/*@
  requires zero: value == 0;
  ensures equal: \result == value;
*/

func NegateZero(value float64) float64 {
	return -value
}

/*@
  requires ordered_sum: left + right >= 0;
  ensures average: \result == (left + right) / 2;
*/

func HalfSum(left, right float64) float64 {
	sum := left + right
	/*@ assert sum == left + right; */
	sum /= 2
	return sum
}

/*@
  requires iterations: count >= 0;
  requires bounds: 0 <= value && value <= 1;
  ensures bounds: 0 <= \result && \result <= 1;
*/

func RepeatedHalving(value float64, count int) float64 {
	/*@
	  loop invariant bounds: 0 <= value && value <= 1;
	  loop invariant nonincreasing: value * 0.5 <= value;
	*/
	for range count {
		value *= 0.5
	}
	return value
}
