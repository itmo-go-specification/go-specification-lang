package sort

// BubbleSort sorts arr in ascending order by swapping adjacent elements.
/*@
requires \true;
assigns arr[0 .. len(arr)-1];
*/
func BubbleSort(arr []int) {
	n := len(arr)
	for i := 0; i < n; i++ {
		swapped := false
		for j := 0; j < n-i-1; j++ {
			if arr[j] > arr[j+1] {
				arr[j], arr[j+1] = arr[j+1], arr[j]
				swapped = true
			}
		}
		if !swapped {
			return
		}
	}
}
