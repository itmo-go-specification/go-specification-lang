package success

import "math"

/*@
  requires bounds: 0.1 <= value && value <= 1;
  ensures scaled: \result == (value - 0.1) * 2;
*/

func Scale32(value float32) float32 {
	value -= 0.1
	return value * 2
}

/*@
  requires ordered: value == value;
  ensures exact: \result == value;
*/

func RoundTrip32(value float32) float32 {
	return float32(float64(value))
}

/*@
  ensures unordered: \result <==> (value != value);
*/

func IsNaN32(value float32) bool {
	return math.IsNaN(float64(value))
}

/*@
  ensures unordered: \result != \result;
*/

func NaN32() float32 {
	return float32(math.NaN())
}

/*@
  ensures infinite: \result;
*/

func Infinity32(sign int) bool {
	value := float32(math.Inf(sign))
	return math.IsInf(float64(value), sign)
}
