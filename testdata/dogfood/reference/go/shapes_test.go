package reference

import "testing"

func TestTotal(t *testing.T) {
	if got := Total(Rect{Width: 2, Height: 3}); got != 6 {
		t.Fatalf("Total = %v, want 6", got)
	}
}
