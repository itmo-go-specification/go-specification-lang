package failure

// FirstPositive uses the same scan as the success example. Each clause
// makes a wrong prediction about a different exit from the block.
func FirstPositive(a []int) int {
	/*@
	  loop invariant 0 <= i <= len(a);
	  loop variant len(a) - i;
	*/
	for i := 0; i < len(a); i++ {
		/*@
		  breaks stopped: a[i] < 0;
		  continues skipped: a[i] == 0;
		  returns found: \result == i + 1;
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
