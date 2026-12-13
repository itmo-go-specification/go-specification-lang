package notation

// SumPositive sums all elements of a, which must be nonnegative.
/*@
requires n == len(a);
requires \forall i integer; (0 <= i) && (i < n) ==> a[i] >= 0;
ensures \result >= 0;
*/
func SumPositive(a []int, n int) int {
	s := 0

	/*@
	loop invariant (0 <= i) && (i <= n);
	loop invariant \forall j integer; (0 <= j) && (j < n) ==> a[j] >= 0;
	loop invariant s >= 0;
	*/
	for i := 0; i < n; i++ {
		s += a[i]
	}
	return s
}

// FirstElement returns the first element of the nonempty prefix a[:n].
/*@
requires (0 < n) && (n <= len(a));
ensures \exists i integer; (0 <= i) && (i < n) && (\result == a[i]);
*/
func FirstElement(a []int, n int) int {
	return a[0]
}
