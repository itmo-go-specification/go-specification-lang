package success

// AddOne returns x plus one.
/*@
requires x >= 0;
ensures res == x + 1;
assigns \nothing;
*/
func AddOne(x int) (res int) {
	return x + 1
}

// Diff subtracts a from b.
/*@
requires b > a;
ensures res == b - a;
assigns \nothing;
*/
func Diff(a, b int) (res int) {
	return b - a
}

// Double returns twice n.
/*@
requires n >= 0;
ensures res == n * 2;
assigns \nothing;
*/
func Double(n int) (res int) {
	return n * 2
}

// Divide returns the integer quotient of n divided by d.
/*@
requires d != 0;
ensures res == n / d;
assigns \nothing;
*/
func Divide(n, d int) (res int) {
	return n / d
}

// Modulo returns the remainder of n divided by d.
/*@
requires d != 0;
ensures res == n % d;
assigns \nothing;
*/
func Modulo(n, d int) (res int) {
	return n % d
}

// Abs returns the absolute value of x.
/*@
requires x >= 0;
ensures res >= 0;
assigns \nothing;
*/
func Abs(x int) (res int) {
	if x < 0 {
		return -x
	}
	return x
}

// Clamp limits x to the inclusive range [lo, hi].
/*@
requires lo <= hi;
ensures res >= lo;
ensures res <= hi;
assigns \nothing;
*/
func Clamp(x, lo, hi int) (res int) {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// Increment returns the successor of n.
/*@
requires n > 0;
ensures res == \old(n) + 1;
assigns \nothing;
*/
func Increment(n int) (res int) {
	return n + 1
}

// FortyTwo returns the constant 42.
/*@
requires \true;
ensures res == 42;
assigns \nothing;
*/
func FortyTwo() (res int) {
	return 42
}

// TriangleNumber returns the sum of the integers from 1 through n.
/*@
requires n >= 0;
ensures res == n * (n + 1) / 2;
assigns \nothing;
*/
func TriangleNumber(n int) (res int) {
	return n * (n + 1) / 2
}
