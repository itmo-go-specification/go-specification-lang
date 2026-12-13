package spec_comb

import "testing"

func TestHasZero(t *testing.T) {
	for _, tc := range []struct {
		a    []int
		n    int
		want bool
	}{
		{nil, 0, false},
		{[]int{0}, 0, false},
		{[]int{0, 2}, 1, true},
		{[]int{-1, 2, 0}, 2, false},
		{[]int{-1, 2, 0}, 3, true},
		{[]int{-1, 2}, 2, false},
	} {
		if got := HasZero(tc.a, tc.n); got != tc.want {
			t.Errorf("HasZero(%v, %d) = %t, want %t", tc.a, tc.n, got, tc.want)
		}
	}
}

func TestIsSorted(t *testing.T) {
	for _, tc := range []struct {
		a    []int
		n    int
		want bool
	}{
		{nil, 0, true},
		{[]int{3, 1}, 1, true},
		{[]int{-2, 0, 0, -1}, 3, true},
		{[]int{-2, 0, 0, -1}, 4, false},
		{[]int{2, 1, 3}, 3, false},
	} {
		if got := IsSorted(tc.a, tc.n); got != tc.want {
			t.Errorf("IsSorted(%v, %d) = %t, want %t", tc.a, tc.n, got, tc.want)
		}
	}
}

func TestFact(t *testing.T) {
	for _, tc := range []struct{ n, want int }{
		{0, 1}, {1, 1}, {2, 2}, {5, 120}, {10, 3628800},
	} {
		if got := fact(tc.n); got != tc.want {
			t.Errorf("fact(%d) = %d, want %d", tc.n, got, tc.want)
		}
	}
}
