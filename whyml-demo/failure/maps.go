package failure

// A key with value zero is still present.
/*@ ensures absent: !\result; */
func StoredZero() bool {
	m := map[int]int{1: 0}
	_, ok := m[1]
	return ok
}

// A read on a nil map is safe, but a write panics.
func NilWrite() {
	var m map[int]int
	m[1]++ //nolint:staticcheck // SA5000 Demonstrates the proof obligation for a write to a nil map.
}
