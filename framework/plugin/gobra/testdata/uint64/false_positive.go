package uint64examples

// FalsePositive demonstrates a false alarm: the contract holds in Go,
// but is expected to fail under mathematical integer arithmetic.
/*@
ensures x == 0;
*/
func FalsePositive() (x uint64) {
	x = 18446744073709551615 // 2^64 - 1; x is the named uint64 result.
	x += 1
	return x
}
