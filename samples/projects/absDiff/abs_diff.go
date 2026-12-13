package absdiff

// absDiff returns the absolute difference between a and b.
/*@
ensures \result >= 0;
*/
func absDiff(a, b int) int {
	d := a - b

	/*@ assert (d >= 0) || (-d >= 0);*/
	if d < 0 {
		d = -d
	}

	/*@ assert d >= 0; */
	return d
}
