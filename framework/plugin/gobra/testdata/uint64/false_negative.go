package uint64examples

// FalseNegative demonstrates a missed bug: the contract fails in Go,
// but is expected to verify under mathematical integer arithmetic.
/*@
ensures x > 0;
*/
func FalseNegative() (x uint64) {
	x = 18446744073709551615 // 2^64 - 1; x is the named uint64 result.
	x += 1
	return x
}
