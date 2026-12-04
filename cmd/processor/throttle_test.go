package main

import (
	"testing"
	"time"

	"github.com/sidpo/nba-live/internal/analytics"
)

func TestThrottle(t *testing.T) {
	th := newThrottle(time.Second)
	a := &analytics.Game{GameID: "a", Status: analytics.StatusLive}
	b := &analytics.Game{GameID: "b", Status: analytics.StatusLive}
	t0 := time.Unix(1000, 0)

	th.mark(a)
	if got := th.due(t0, false); len(got) != 1 {
		t.Fatalf("first write should be immediate, got %d", len(got))
	}
	th.mark(a)
	th.mark(b)
	if got := th.due(t0.Add(500*time.Millisecond), false); len(got) != 1 || got[0] != b {
		t.Fatalf("a is throttled, b is new: got %v", got)
	}
	if th.pending() != 1 {
		t.Fatalf("a should still be pending")
	}
	a.Status = analytics.StatusFinal
	if got := th.due(t0.Add(600*time.Millisecond), false); len(got) != 1 || got[0] != a {
		t.Fatalf("final game bypasses throttle: got %v", got)
	}
	th.mark(b)
	if got := th.due(t0.Add(700*time.Millisecond), true); len(got) != 1 {
		t.Fatalf("all=true flushes everything: got %v", got)
	}
}
