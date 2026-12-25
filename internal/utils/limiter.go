package utils

import (
	"sync"
	"time"
)

// Limiter limits how much each user can do. Every user gets a number of turns back each second,
// and can save them up to the burst.
type Limiter struct {
	perSecond float64
	burst     float64
	now       func() time.Time

	mu      sync.Mutex
	users   map[string]*turns
	cleaned time.Time
}

type turns struct {
	left    float64 // below 0 if turns were taken in advance
	updated time.Time
}

func NewLimiter(perSecond, burst float64) *Limiter {
	return &Limiter{perSecond: perSecond, burst: burst, now: time.Now, users: map[string]*turns{}}
}

// Allow takes a turn, or returns false if the user has none left.
func (l *Limiter) Allow(user string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.refill(user)
	if t.left < 1 {
		return false
	}
	t.left--
	return true
}

// Wait always takes a turn, and returns how long the user has to wait before using it.
func (l *Limiter) Wait(user string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.refill(user)
	t.left--
	if t.left >= 0 {
		return 0
	}
	return time.Duration(-t.left / l.perSecond * float64(time.Second))
}

func (l *Limiter) refill(user string) *turns {
	now := l.now()
	if now.Sub(l.cleaned) > time.Minute {
		l.cleaned = now
		for other, t := range l.users {
			if t.left+now.Sub(t.updated).Seconds()*l.perSecond >= l.burst {
				delete(l.users, other) // has all turns back, so there is nothing to remember
			}
		}
	}

	t, ok := l.users[user]
	if !ok {
		t = &turns{left: l.burst, updated: now}
		l.users[user] = t
	}
	t.left = min(l.burst, t.left+now.Sub(t.updated).Seconds()*l.perSecond)
	t.updated = now
	return t
}

// Counter limits how many things a user can have open at the same time.
type Counter struct {
	max  int
	mu   sync.Mutex
	open map[string]int
}

func NewCounter(max int) *Counter {
	return &Counter{max: max, open: map[string]int{}}
}

// Open returns false if the user has too many open already. Call Close after every true.
func (c *Counter) Open(user string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open[user] >= c.max {
		return false
	}
	c.open[user]++
	return true
}

func (c *Counter) Close(user string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open[user]--
	if c.open[user] == 0 {
		delete(c.open, user)
	}
}
