package failure

// Each function has a bug or a wrong contract; Why3 must reject it.

// Off-by-one: the inner loop never compares a[0] with a[1].
/*@
  ensures sorted: \forall integer k, l; 0 <= k <= l < len(a) ==> a[k] <= a[l];
  ensures permuted: permutation(\old(a), a);
*/
func InsertionSortOffByOne(a []int) {
	/*@
	  loop invariant bounds: 1 <= i && (len(a) == 0 || i <= len(a));
	  loop invariant sorted_prefix: \forall integer k, l; 0 <= k <= l < i ==> a[k] <= a[l];
	  loop invariant permuted: permutation(\old(a), a);
	  loop variant len(a) - i;
	*/
	for i := 1; i < len(a); i++ {
		j := i
		/*@
		  loop invariant bounds: 0 <= j <= i;
		  loop invariant sorted_except_j: \forall integer k, l; 0 <= k <= l <= i && k != j && l != j ==> a[k] <= a[l];
		  loop invariant right_of_j: \forall integer l; j < l <= i ==> a[j] < a[l];
		  loop invariant permuted: permutation(\old(a), a);
		  loop variant j;
		*/
		for j > 1 && a[j-1] > a[j] {
			a[j-1], a[j] = a[j], a[j-1]
			j--
		}
	}
}

// Shifting instead of swapping loses elements: the result is sorted but is
// not a permutation of the input.
/*@
  ensures permuted: permutation(\old(a), a);
*/
func ShiftLosesElements(a []int) {
	if len(a) >= 2 && a[0] > a[1] {
		a[0] = a[1]
	}
}

// Go's % truncates: -7 % 2 == -1, so the remainder is not always >= 0.
/*@
  requires nonzero: b != 0;
  ensures euclidean: \result >= 0;
*/
func Rem(a, b int) int {
	return a % b
}

// Division by zero is a run-time panic in Go.
func Div(a, b int) int {
	return a / b
}

// Index out of range is a run-time panic in Go.
/*@ requires len(a) >= 1; */
func Last(a []int) int {
	return a[len(a)]
}

// Calls are evaluated left to right: bump(a) - bump(a) is -1, not 1.
/*@
  requires len(a) >= 1;
  ensures \result == 1;
*/
func Order(a []int) int {
	return bump(a) - bump(a) //nolint:staticcheck // SA4000 Each call mutates a[0], so evaluation order matters.
}

// bump increments a[0] and returns its new value.
/*@
  requires len(a) >= 1;
  ensures a[0] == \old(a[0]) + 1;
  ensures \result == a[0];
*/
func bump(a []int) int {
	a[0]++
	return a[0]
}

// The post statement i += 2 runs on continue, so i skips the bound n and
// the invariant i <= n does not hold for odd n.
/*@ requires n >= 0; */
func ContinueRunsPost(n int) int {
	c := 0
	/*@
	  loop invariant bounds: 0 <= i <= n;
	  loop variant n - i;
	*/
	for i := 0; i < n; i += 2 {
		if i == 0 {
			continue
		}
		c++
	}
	return c
}

// panic must be unreachable.
/*@ requires x >= 0; */
func MustNotPanic(x int) int {
	if x == 0 {
		panic("zero")
	}
	return x
}
