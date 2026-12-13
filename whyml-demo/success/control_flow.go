package success

// Abs returns the absolute value of x.
/*@
  ensures nonneg: \result >= 0;
  ensures value: \result == x || \result == -x;
*/
func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Go's / truncates towards zero and % takes the sign of the dividend.
/*@
  requires nonzero: b != 0;
  ensures identity: \result_0 * b + \result_1 == a;
  ensures rem_sign: (a >= 0 ==> \result_1 >= 0) && (a < 0 ==> \result_1 <= 0);
*/
func DivMod(a, b int) (int, int) {
	return a / b, a % b
}

// Max3 returns the largest of a, b and c.
/*@
  ensures lower: \result >= a && \result >= b && \result >= c;
  ensures choice: \result == a || \result == b || \result == c;
*/
func Max3(a, b, c int) (m int) {
	m = a
	switch {
	case b > m && b >= c:
		m = b
	case c > m:
		m = c
	}
	return
}

// Sum of the elements with a range loop.
/*@
  requires small: \forall integer k; 0 <= k < len(a) ==> 0 <= a[k] <= 10;
  ensures bound: 0 <= \result <= 10 * len(a);
*/
func SumSmall(a []int) int {
	s := 0
	/*@ loop invariant partial: 0 <= s <= 10 * i; */
	for i := range a {
		s += a[i]
	}
	return s
}

// `continue` in a Go for loop still runs the post statement i++. A native
// WhyML `continue` would skip it and the loop would not terminate.
/*@
  requires n >= 0;
  ensures \result == n / 2;
*/
func CountOdd(n int) int {
	c := 0
	/*@
	  loop invariant bounds: 0 <= i <= n;
	  loop invariant counted: c == i / 2;
	  loop variant n - i;
	*/
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			continue
		}
		c++
	}
	return c
}

// `break` inside a switch only leaves the switch, not the loop.
/*@
  requires n >= 0;
  ensures \result == n;
*/
func BreakInSwitch(n int) int {
	steps := 0
	/*@
	  loop invariant 0 <= i <= n && steps == i;
	  loop variant n - i;
	*/
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			break //nolint:staticcheck // SA4011 Test that the translator exits only the switch and still executes steps++.
		}
		steps++
	}
	return steps
}

// A labeled break leaves the outer loop; the result tells whether v occurs.
/*@
  ensures found: \result ==> (\exists integer k; 0 <= k < len(a) && a[k] == v);
  ensures absent: !\result ==> (\forall integer k; 0 <= k < len(a) ==> a[k] != v);
*/
func Contains(a []int, v int) bool {
	found := false
	/*@
	  loop invariant bounds: 0 <= i <= len(a);
	  loop invariant not_yet: !found && (\forall integer k; 0 <= k < i ==> a[k] != v);
	  loop variant len(a) - i;
	*/
outer:
	for i := 0; i < len(a); i++ {
		if a[i] == v {
			found = true
			break outer
		}
	}
	return found
}

// Parameters are mutable local variables in Go; the postcondition refers to
// the value passed by the caller.
/*@
  requires n >= 0;
  ensures \result == n * (n + 1) / 2;
*/
func Triangle(n int) int {
	s := 0
	/*@
	  loop invariant 0 <= n <= \old(n);
	  loop invariant s + n * (n + 1) / 2 == \old(n) * (\old(n) + 1) / 2;
	  loop variant n;
	*/
	for n > 0 {
		s += n
		n--
	}
	return s
}

// Calls in one expression are evaluated left to right.
/*@
  requires len(a) >= 2;
  ensures \result == \old(a[0]) + 1;
  ensures a[0] == \old(a[0]) + 2;
*/
func IncTwice(a []int) int {
	return bump(a) + bump(a) - bump0(a)
}

// bump increments a[0] and returns its new value.
/*@
  requires len(a) >= 1;
  ensures a[0] == \old(a[0]) + 1;
  ensures \forall integer k; 1 <= k < len(a) ==> a[k] == \old(a[k]);
  ensures \result == a[0];
*/
func bump(a []int) int {
	a[0]++
	return a[0]
}

// bump0 returns the first element of a.
/*@
  requires len(a) >= 1;
  ensures \result == a[0];
*/
func bump0(a []int) int {
	return a[0]
}
