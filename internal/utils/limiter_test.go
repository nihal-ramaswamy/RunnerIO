package utils

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	limiter := NewLimiter(5, 10)
	limiter.now = func() time.Time { return now }

	for i := range 10 {
		if !limiter.Allow("a") {
			t.Fatalf("Expected request %v to be allowed", i)
		}
	}
	if limiter.Allow("a") {
		t.Errorf("Expected the request after the burst to be refused")
	}
	if !limiter.Allow("b") {
		t.Errorf("Expected someone else to be allowed")
	}

	now = now.Add(200 * time.Millisecond)
	if !limiter.Allow("a") || limiter.Allow("a") {
		t.Errorf("Expected exactly one turn back after 200 ms")
	}

	// Users with all their turns are forgotten, so this does not grow for ever
	now = now.Add(2 * time.Minute)
	limiter.Allow("c")
	if len(limiter.users) != 1 {
		t.Errorf("Expected 1 user, got %v", len(limiter.users))
	}
}

func TestLimiterWait(t *testing.T) {
	now := time.Unix(1000, 0)
	limiter := NewLimiter(5, 10)
	limiter.now = func() time.Time { return now }

	for range 10 {
		if wait := limiter.Wait("a"); wait != 0 {
			t.Fatalf("Expected no wait during the burst, got %v", wait)
		}
	}
	for i := 1; i <= 3; i++ {
		if wait := limiter.Wait("a"); wait != time.Duration(i)*200*time.Millisecond {
			t.Errorf("Expected a wait of %v ms, got %v", i*200, wait)
		}
	}
}

func TestCounter(t *testing.T) {
	counter := NewCounter(2)
	if !counter.Open("a") || !counter.Open("a") || counter.Open("a") {
		t.Errorf("Expected exactly 2 to be allowed")
	}
	if !counter.Open("b") {
		t.Errorf("Expected someone else to be allowed")
	}
	counter.Close("a")
	if !counter.Open("a") {
		t.Errorf("Expected a place after closing one")
	}
	counter.Close("b")
	if len(counter.open) != 1 {
		t.Errorf("Expected b to be forgotten, got %v", counter.open)
	}
}
