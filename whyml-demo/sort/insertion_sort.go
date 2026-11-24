package sort

// InsertionSort sorts a in place: a[0..i) is sorted after the i-th outer
// iteration; the inner loop moves a[i] left by swapping it with its larger
// neighbours.
//
// The postconditions say that the result is sorted and is a permutation of
// the input (\old(a) is the content of a on entry).
/*@
  ensures sorted: \forall integer k, l; 0 <= k <= l < len(a) ==> a[k] <= a[l];
  ensures permuted: permutation(\old(a), a);
*/
func InsertionSort(a []int) {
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
		for j > 0 && a[j-1] > a[j] {
			a[j-1], a[j] = a[j], a[j-1]
			j--
		}
	}
}
