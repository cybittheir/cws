package http

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	limiter := newRateLimiter(2, time.Minute)
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	if !limiter.Allow("a", now) || !limiter.Allow("a", now.Add(time.Second)) {
		t.Fatal("the first two attempts must pass")
	}

	if limiter.Allow("a", now.Add(2*time.Second)) {
		t.Error("the third attempt within the window must be rejected")
	}

	if !limiter.Allow("b", now.Add(2*time.Second)) {
		t.Error("another key has its own budget")
	}

	if !limiter.Allow("a", now.Add(2*time.Minute)) {
		t.Error("attempts must pass again after the window")
	}
}
