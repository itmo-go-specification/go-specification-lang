package success

// FirstPositive scans up to the first zero. It returns the index of the
// first positive value in that prefix, or -1 if the prefix has none.
func FirstPositive(a []int) int {
	/*@
	  loop invariant 0 <= i <= len(a);
	  loop variant len(a) - i;
	*/
	for i := 0; i < len(a); i++ {
		/*@
		  breaks stopped: a[i] == 0;
		  continues skipped: a[i] < 0;
		  returns found: \result == i && a[i] > 0;
		*/
		{
			if a[i] == 0 {
				break
			}
			if a[i] < 0 {
				continue
			}
			return i
		}
	}
	return -1
}
