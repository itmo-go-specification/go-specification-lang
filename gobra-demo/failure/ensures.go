package failure

// AddOneWrongSimple adds one despite a contract that requires adding two.
/*@
requires x >= 0;
ensures res == x + 2;
assigns \nothing;
*/
func AddOneWrongSimple(x int) (res int) {
	return x + 1
}
