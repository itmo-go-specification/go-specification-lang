package assertions

import "testing"

func TestAbsDiff(t *testing.T) {
	for _, tc := range []struct{ a, b, want int }{
		{3, 3, 0}, {2, 7, 5}, {7, 2, 5}, {-3, 4, 7}, {-2, -8, 6},
	} {
		if got := absDiff(tc.a, tc.b); got != tc.want {
			t.Errorf("absDiff(%d, %d) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestClamp(t *testing.T) {
	for _, tc := range []struct{ x, want int }{
		{-1, 0}, {0, 0}, {42, 42}, {100, 100}, {101, 100},
	} {
		if got := clamp(tc.x); got != tc.want {
			t.Errorf("clamp(%d) = %d, want %d", tc.x, got, tc.want)
		}
	}
}

func TestDiv(t *testing.T) {
	for _, tc := range []struct{ x, y, want int }{
		{0, 3, 0}, {6, 2, 3}, {7, 3, 2}, {-7, 3, -2}, {7, -3, -2}, {-7, -3, 2},
	} {
		if got := div(tc.x, tc.y); got != tc.want {
			t.Errorf("div(%d, %d) = %d, want %d", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct{ x, want int }{
		{-7, 7}, {0, 0}, {7, 7},
	} {
		if got := normalize(tc.x); got != tc.want {
			t.Errorf("normalize(%d) = %d, want %d", tc.x, got, tc.want)
		}
	}
}
