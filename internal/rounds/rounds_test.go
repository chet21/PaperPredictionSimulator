package rounds

import "testing"

func TestDetermineResult(t *testing.T) {
	if got := DetermineResult(100, 101); got != ResultUP {
		t.Fatalf("expected UP, got %s", got)
	}
	if got := DetermineResult(100, 99); got != ResultDOWN {
		t.Fatalf("expected DOWN, got %s", got)
	}
	if got := DetermineResult(100, 100); got != ResultDRAW {
		t.Fatalf("expected DRAW, got %s", got)
	}
}
