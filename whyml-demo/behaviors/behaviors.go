package behaviors

// Each behavior's assumes clauses form a guard over the entry state. Its
// requires and ensures are translated as guard -> clause. complete and
// disjoint behaviors become standalone goals quantified over the parameters,
// with only the function's global requires as hypotheses.

// Clamp: the three guards partition the allowed inputs, so both the
// complete and the disjoint goals are proved.
/*@
  requires x >= -100;
  behavior negative:
    assumes x < 0;
    ensures \result == 0;
  behavior small:
    assumes x >= 0;
    assumes x < 10;
    ensures \result == x;
  behavior large:
    assumes x >= 10;
    requires x <= 1000;
    ensures \result == 10;
  complete behaviors;
  disjoint behaviors negative, small, large;
*/
func Clamp(x int) int {
	if x < 0 {
		return 0
	}
	if x >= 10 {
		return 10
	}
	return x
}

// Gap: no behavior covers x == 0, so complete behaviors is not proved.
// The pairwise disjoint goal is proved.
/*@
  behavior negative:
    assumes x < 0;
    ensures \result == -1;
  behavior positive:
    assumes x > 0;
    ensures \result == 1;
  complete behaviors;
  disjoint behaviors;
*/
func Gap(x int) int {
	if x < 0 {
		return -1
	}
	return 1
}

// Overlap: both guards hold at x == 0. The behavior requires x < 0 does not
// help: it constrains callers, not the disjointness goal, so disjoint
// behaviors is not proved. complete behaviors is proved.
/*@
  behavior nonpositive:
    assumes x <= 0;
    requires x < 0;
    ensures \result == 0;
  behavior nonnegative:
    assumes x >= 0;
    ensures \result == x;
  complete behaviors;
  disjoint behaviors;
*/
func Overlap(x int) int {
	if x < 0 {
		return 0
	}
	return x
}
