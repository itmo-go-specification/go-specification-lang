package loop

import "testing"

func TestIsSorted(t *testing.T) {
	for _, tc := range []struct {
		a    []int
		want int
	}{
		{nil, 1},
		{[]int{4}, 1},
		{[]int{-1, 0, 0, 5}, 1},
		{[]int{2, 1, 3}, 0},
		{[]int{1, 3, 2}, 0},
	} {
		if got := isSorted(tc.a); got != tc.want {
			t.Errorf("isSorted(%v) = %d, want %d", tc.a, got, tc.want)
		}
	}
}

func TestMax(t *testing.T) {
	for _, tc := range []struct {
		a    []int
		want int
	}{
		{[]int{-7}, -7},
		{[]int{-2, -5, -4}, -2},
		{[]int{1, 4, 4, 0}, 4},
		{[]int{-3, 0, 6}, 6},
	} {
		if got := max(tc.a); got != tc.want {
			t.Errorf("max(%v) = %d, want %d", tc.a, got, tc.want)
		}
	}
}

func TestSumN(t *testing.T) {
	for _, tc := range []struct{ n, want int }{
		{0, 0}, {1, 1}, {2, 3}, {10, 55}, {100, 5050},
	} {
		if got := sumN(tc.n); got != tc.want {
			t.Errorf("sumN(%d) = %d, want %d", tc.n, got, tc.want)
		}
	}
}
