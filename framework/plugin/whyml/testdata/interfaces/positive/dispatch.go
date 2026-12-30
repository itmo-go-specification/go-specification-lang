package positive

type Picker interface {
	Pick(x int) int
}

type Keep int
type Replace int

/*@ ensures kept: \result == k; */
func (k Keep) Pick(x int) int { return int(k) }

/*@ ensures replaced: \result == x; */
func (r Replace) Pick(x int) int { return x }

// Choose selects an implementation at run time.
/*@
  ensures first: keep ==> \result == a;
  ensures second: !keep ==> \result == b;
*/
func Choose(keep bool, a, b int) int {
	var p Picker = Keep(a)
	if !keep {
		p = Replace(a)
	}
	return p.Pick(b)
}

/*@ ensures copied: \result == a; */
func Copy(a, b int) int {
	k := Keep(a)
	var p Picker = k
	k = Keep(b)
	var boxed any = p
	return int(boxed.(Keep))
}

// Guard calls Pick only on a non-nil interface.
/*@
  ensures empty: !set ==> \result == b;
  ensures present: set ==> \result == a;
*/
func Guard(set bool, a, b int) int {
	var p Picker
	if set {
		p = Keep(a)
	}
	if p == nil {
		return b
	}
	return p.Pick(b)
}

// Extract distinguishes Keep from int even when both hold zero.
/*@
  ensures found: named ==> (\result_0 == a && \result_1);
  ensures absent: !named ==> (\result_0 == 0 && !\result_1);
*/
func Extract(named bool, a int) (int, bool) {
	var v any = a
	if named {
		v = Keep(a)
	}
	k, ok := v.(Keep)
	return int(k), ok
}
