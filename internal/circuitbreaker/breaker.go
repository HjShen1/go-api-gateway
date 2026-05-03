package circuitbreaker

import (
	"errors"
	"sync"
	"time"
)

// ErrOpen is returned when the circuit breaker is in the Open state.
var ErrOpen = errors.New("circuit breaker is open")

type State int

const (
	StateClosed   State = iota
	StateOpen
	StateHalfOpen
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "Closed"
	case StateOpen:
		return "Open"
	case StateHalfOpen:
		return "Half-Open"
	default:
		return "Unknown"
	}
}

type Config struct {
	FailureThreshold int
	CooldownDuration time.Duration
}

var DefaultConfig = Config{
	FailureThreshold: 3,
	CooldownDuration: 10 * time.Second,
}

// Breaker is a per-backend circuit breaker with three states: Closed → Open → Half-Open → Closed.
type Breaker struct {
	config       Config
	mu           sync.Mutex
	state        State
	failureCount int
	openedAt     time.Time
}

func New(cfg Config) *Breaker {
	return &Breaker{config: cfg, state: StateClosed}
}

// Allow returns true if the request should be forwarded.
// In Half-Open state only the first probe request is allowed through.
func (b *Breaker) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		return true
	case StateOpen:
		if time.Since(b.openedAt) >= b.config.CooldownDuration {
			b.state = StateHalfOpen
			return true
		}
		return false
	case StateHalfOpen:
		return false
	default:
		return false
	}
}

func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case StateClosed:
		b.failureCount = 0
	case StateHalfOpen:
		b.state = StateClosed
		b.failureCount = 0
	}
}

func (b *Breaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case StateClosed:
		b.failureCount++
		if b.failureCount >= b.config.FailureThreshold {
			b.tripToOpen()
		}
	case StateHalfOpen:
		b.tripToOpen()
	}
}

func (b *Breaker) tripToOpen() {
	b.state = StateOpen
	b.openedAt = time.Now()
}

func (b *Breaker) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}
