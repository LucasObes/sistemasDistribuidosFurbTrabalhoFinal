package engine

import (
	"testing"
	"time"
)

func TestUnstableDelayStaysWithinJitter(t *testing.T) {
	u := &Unstable{LatencyMS: 2000, JitterMS: 1500}

	seen := map[time.Duration]bool{}

	for range 200 {
		d := u.Delay()

		if d < 500*time.Millisecond || d > 3500*time.Millisecond {
			t.Fatalf("delay %v outside 2000±1500ms", d)
		}

		seen[d] = true
	}

	if len(seen) < 10 {
		t.Fatalf("expected varied delays, got %d distinct values", len(seen))
	}
}

func TestUnstableDelayNeverNegative(t *testing.T) {
	u := &Unstable{LatencyMS: 100, JitterMS: 1000}

	for range 200 {
		if d := u.Delay(); d < 0 {
			t.Fatalf("negative delay %v", d)
		}
	}
}

func TestUnstableDelayWithoutJitterIsFixed(t *testing.T) {
	u := &Unstable{LatencyMS: 1234}

	if d := u.Delay(); d != 1234*time.Millisecond {
		t.Fatalf("delay = %v, want 1234ms", d)
	}
}
