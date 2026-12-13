//go:build exclude

package contracts

// count counts occurrences of v in the first n elements of a.
/*@
assigns \nothing;
ensures bound: 0 <= \result <= n;
*/
func count(a []int, n int, v int) int {
	var counted = 0

	for i := 0; i < n; i++ {
		if a[i] == v {
			counted += 1
		}
	}
	return counted
}

// countPrefix counts occurrences of v in the first n elements of a.
/*@
requires 0 <= n;
assigns \nothing;
ensures bound: (0 <= \result) && (\result <= n);
*/
func countPrefix(a []int, n int, v int) int {
	c := 0
	for i := 0; i < n; i++ {
		if a[i] == v {
			c++
		}
	}
	return c
}
