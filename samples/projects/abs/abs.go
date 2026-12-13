package notation

// Abs returns the absolute value of x.
/*@
assigns \nothing;
ensures (\result == x) || (\result == -x);
ensures \result >= 0;
*/
func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
