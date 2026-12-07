/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package products

import (
	"sync"
	"time"
)

type cbState int

const (
	stateClosed cbState = iota
	stateOpen
	stateHalfOpen
)

func (s cbState) String() string {
	switch s {
	case stateOpen:
		return "OPEN"
	case stateHalfOpen:
		return "HALF_OPEN"
	default:
		return "CLOSED"
	}
}

// CircuitBreaker is a count-based circuit breaker with the semantics and the
// defaults the Java gateway configures for resilience4j: a sliding window of the
// last 100 calls, evaluated from the 10th call on, opening at a failure rate of
// 50% or more, staying open for 10s, then letting 10 trial calls through
// half-open before it decides to close or to open again.
type CircuitBreaker struct {
	mu sync.Mutex

	windowSize        int
	minimumCalls      int
	failureThreshold  float64 // percent
	openWait          time.Duration
	halfOpenPermitted int
	now               func() time.Time

	state cbState
	// generation changes with every state transition, so the outcome of a call
	// permitted in one state is never counted in the next.
	generation uint64
	outcomes   []bool // ring buffer, true = failed
	next       int
	recorded   int
	failed     int
	openedAt   time.Time

	halfOpenStarted  int
	halfOpenDone     int
	halfOpenFailures int
}

// Permit is a call the breaker let through. Settle it with exactly one of
// Record or Release.
type Permit struct {
	generation uint64
}

func NewCircuitBreaker() *CircuitBreaker {
	return &CircuitBreaker{
		windowSize:        100,
		minimumCalls:      10,
		failureThreshold:  50,
		openWait:          10 * time.Second,
		halfOpenPermitted: 10,
		now:               time.Now,
		outcomes:          make([]bool, 100),
	}
}

// Allow says whether a call may go through.
func (cb *CircuitBreaker) Allow() (Permit, bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	switch cb.state {
	case stateOpen:
		if cb.now().Sub(cb.openedAt) < cb.openWait {
			return Permit{}, false
		}
		cb.transition(stateHalfOpen)
		fallthrough
	case stateHalfOpen:
		if cb.halfOpenStarted >= cb.halfOpenPermitted {
			return Permit{}, false
		}
		cb.halfOpenStarted++
	}
	return Permit{generation: cb.generation}, true
}

// Record counts the outcome of a permitted call.
func (cb *CircuitBreaker) Record(p Permit, failed bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if p.generation != cb.generation {
		return // permitted before the last state change
	}
	switch cb.state {
	case stateHalfOpen:
		cb.halfOpenDone++
		if failed {
			cb.halfOpenFailures++
		}
		if cb.halfOpenDone >= cb.halfOpenPermitted {
			if rate(cb.halfOpenFailures, cb.halfOpenDone) >= cb.failureThreshold {
				cb.trip()
			} else {
				cb.transition(stateClosed)
			}
		}
	case stateClosed:
		if cb.recorded == cb.windowSize {
			if cb.outcomes[cb.next] {
				cb.failed--
			}
		} else {
			cb.recorded++
		}
		cb.outcomes[cb.next] = failed
		if failed {
			cb.failed++
		}
		cb.next = (cb.next + 1) % cb.windowSize
		if cb.recorded >= cb.minimumCalls && rate(cb.failed, cb.recorded) >= cb.failureThreshold {
			cb.trip()
		}
	}
}

// Release settles a permitted call without counting it, for a call the client
// gave up on: it says nothing about the service.
func (cb *CircuitBreaker) Release(p Permit) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	if p.generation == cb.generation && cb.state == stateHalfOpen && cb.halfOpenStarted > 0 {
		cb.halfOpenStarted--
	}
}

func (cb *CircuitBreaker) State() string {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state.String()
}

func (cb *CircuitBreaker) trip() {
	cb.transition(stateOpen)
	cb.openedAt = cb.now()
}

func (cb *CircuitBreaker) transition(to cbState) {
	cb.state = to
	cb.generation++
	for i := range cb.outcomes {
		cb.outcomes[i] = false
	}
	cb.next, cb.recorded, cb.failed = 0, 0, 0
	cb.halfOpenStarted, cb.halfOpenDone, cb.halfOpenFailures = 0, 0, 0
}

func rate(failed, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(failed) * 100 / float64(total)
}
