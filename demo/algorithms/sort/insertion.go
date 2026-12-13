package sort

// InsertionSort sorts arr in ascending order by inserting each element into the sorted prefix.
/*@
requires \true;
assigns arr[0 .. len(arr)-1];
*/
func InsertionSort(arr []int) {
	for i := 1; i < len(arr); i++ {
		key := arr[i]
		j := i - 1
		for j >= 0 && arr[j] > key {
			arr[j+1] = arr[j]
			j--
		}
		arr[j+1] = key
	}
}
