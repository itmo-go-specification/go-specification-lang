package failure

/*@
  ensures reflexive: \result == \true;
*/

func AlwaysEqualToSelf(value float64) bool {
	return value == value
}

/*@
  ensures positive: \result ==> value > 0;
*/

func StrictlyPositive(value float64) bool {
	return value >= 0
}

/*@
  requires boundary: value == 9007199254740992.0;
  ensures restored: \result == value;
*/

func IncrementThenDecrement(value float64) float64 {
	value++
	value--
	return value
}
