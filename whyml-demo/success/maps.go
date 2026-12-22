package success

// Lookup distinguishes a missing key from a stored zero.
/*@
  ensures value: \result_0 == counts[key];
  ensures present: \result_1 <==> has(counts, key);
  ensures missing: !has(counts, key) ==> \result_0 == 0;
*/
func Lookup(counts map[string]int, key string) (int, bool) {
	value, ok := counts[key]
	return value, ok
}

// Increment changes only the requested counter.
/*@
  requires writable: counts != \null;
  ensures present: has(counts, key);
  ensures incremented: counts[key] == \old(counts[key]) + 1;
  ensures new_key: !\old(has(counts, key)) ==> len(counts) == \old(len(counts)) + 1;
*/
func Increment(counts map[string]int, key string) {
	counts[key]++
}

// Take removes the key even when its value is zero. A nil map is safe.
/*@
  ensures removed: !has(m, k) && m[k] == 0;
  ensures previous: \result == \old(m[k]);
  ensures preserved: \forall integer j; j != k ==> m[j] == \old(m[j]);
*/
func Take(m map[int]int, k int) int {
	value := m[k]
	delete(m, k)
	return value
}

// CountOnce counts distinct keys, including when both inputs are equal.
/*@
  ensures same: a == b ==> \result == 1;
  ensures different: a != b ==> \result == 2;
*/
func CountOnce(a, b int) int {
	seen := make(map[int]bool, 2)
	seen[a] = true
	seen[b] = true
	return len(seen)
}

/*@ ensures \result == "ready"; */
func Status() string {
	names := map[bool]string{true: "ready"}
	return names[true]
}

// FindPositive may return any key with a positive count.
/*@ ensures \result_1 ==> has(m, \result_0) && m[\result_0] > 0; */
func FindPositive(m map[string]int) (string, bool) {
	for key, value := range m {
		if value > 0 {
			return key, true
		}
	}
	return "", false
}

// Swapping two entries reads both original values before either write.
/*@
  requires m != nil;
  ensures m[a] == \old(m[b]) && m[b] == \old(m[a]);
*/
func SwapEntries(m map[int]int, a, b int) {
	m[a], m[b] = m[b], m[a]
}

// ClearThroughAlias also works on a nil map.
/*@ ensures len(m) == 0;
  ensures \forall integer k; !has(m, k) && m[k] == 0; */
func ClearThroughAlias(m map[int]int) {
	other := m
	clear(other)
}

// CountPair builds a frequency table for two observations.
/*@
  ensures first: \result[a] == (a == b ? 2 : 1);
  ensures second: \result[b] == \result[a];
  ensures size: len(\result) == (a == b ? 1 : 2);
*/
func CountPair(a, b int) map[int]int {
	counts := make(map[int]int)
	counts[a]++
	counts[b]++
	return counts
}

// Reset removes all counters, including entries whose value was zero.
/*@ ensures empty: len(counts) == 0; */
func Reset(counts map[int]int) {
	clear(counts)
}
