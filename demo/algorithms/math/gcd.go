package math

// GCD computes the greatest common divisor of a and b recursively.
/*@
requires (a >= 0) && (b >= 0);
ensures res >= 0;
assigns \nothing;
*/
func GCD(a, b int) (res int) {
	if b == 0 {
		return a
	}
	return GCD(b, a%b)
}

// GCDIterative computes the greatest common divisor of a and b in a loop.
/*@
requires (a >= 0) && (b >= 0);
ensures res >= 0;
assigns \nothing;
*/
func GCDIterative(a, b int) (res int) {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
