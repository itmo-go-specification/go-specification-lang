package failure

/*@
  requires boundary: value == 16777216;
  ensures increased: \result > value;
*/

func Increment32(value float32) float32 {
	value++
	return value
}

/*@
  requires boundary: value == 16777217;
  ensures restored: \result == value;
*/

func NarrowThenWiden(value float64) float64 {
	return float64(float32(value))
}
