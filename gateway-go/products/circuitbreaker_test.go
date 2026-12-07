/*
 * Copyright 2026 steadybit GmbH. All rights reserved.
 */

package products

import (
	"testing"
	"time"
)

func newTestBreaker(now *time.Time) *CircuitBreaker {
	cb := NewCircuitBreaker()
	cb.now = func() time.Time { return *now }
	return cb
}

func call(cb *CircuitBreaker, failed bool) bool {
	permit, ok := cb.Allow()
	if !ok {
		return false
	}
	cb.Record(permit, failed)
	return true
}

func TestBreakerNeedsTheMinimumNumberOfCalls(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 9; i++ {
		call(cb, true)
	}
	if cb.State() != "CLOSED" {
		t.Fatalf("9 failures must not open the breaker, it is %s", cb.State())
	}
	call(cb, true)
	if cb.State() != "OPEN" {
		t.Fatalf("10 failures must open the breaker, it is %s", cb.State())
	}
}

func TestBreakerOpensAtHalfTheCallsFailing(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 6; i++ {
		call(cb, false)
	}
	for i := 0; i < 4; i++ {
		call(cb, true)
	}
	if cb.State() != "CLOSED" {
		t.Fatalf("40%% failures must not open the breaker")
	}
	call(cb, true) // 5 of 11
	if cb.State() != "CLOSED" {
		t.Fatalf("45%% failures must not open the breaker")
	}
	call(cb, true) // 6 of 12
	if cb.State() != "OPEN" {
		t.Fatalf("50%% failures must open the breaker")
	}
}

func TestBreakerHalfOpensAfterTheWaitAndCloses(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 10; i++ {
		call(cb, true)
	}
	if _, ok := cb.Allow(); ok {
		t.Fatalf("an open breaker must reject calls")
	}
	now = now.Add(10 * time.Second)
	for i := 0; i < 10; i++ {
		if !call(cb, false) {
			t.Fatalf("half-open must permit 10 trial calls, rejected call %d", i+1)
		}
	}
	if cb.State() != "CLOSED" {
		t.Fatalf("successful trial calls must close the breaker, it is %s", cb.State())
	}
}

func TestBreakerReopensWhenTrialCallsFail(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 10; i++ {
		call(cb, true)
	}
	now = now.Add(10 * time.Second)
	for i := 0; i < 10; i++ {
		call(cb, i%2 == 0)
	}
	if cb.State() != "OPEN" {
		t.Fatalf("50%% failing trial calls must open the breaker again, it is %s", cb.State())
	}
}

func TestBreakerSlidingWindowForgetsOldCalls(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 100; i++ {
		call(cb, false)
	}
	for i := 0; i < 49; i++ {
		call(cb, true)
	}
	if cb.State() != "CLOSED" {
		t.Fatalf("49 failures in a window of 100 must not open the breaker")
	}
	call(cb, true)
	if cb.State() != "OPEN" {
		t.Fatalf("50 failures in a window of 100 must open the breaker")
	}
}

func TestAnOutcomeFromBeforeAStateChangeIsNotCounted(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	stale, _ := cb.Allow() // permitted while closed
	for i := 0; i < 10; i++ {
		call(cb, true)
	}
	now = now.Add(10 * time.Second)
	if _, ok := cb.Allow(); !ok { // half-open now, first trial call
		t.Fatalf("half-open must permit a trial call")
	}
	cb.Record(stale, true)
	if cb.halfOpenDone != 0 {
		t.Fatalf("a call permitted while closed must not count as a half-open trial")
	}
}

func TestAReleasedTrialCallFreesItsSlot(t *testing.T) {
	now := time.Now()
	cb := newTestBreaker(&now)
	for i := 0; i < 10; i++ {
		call(cb, true)
	}
	now = now.Add(10 * time.Second)
	for i := 0; i < 10; i++ {
		p, _ := cb.Allow()
		cb.Release(p)
	}
	for i := 0; i < 10; i++ {
		if !call(cb, false) {
			t.Fatalf("released trial calls must not use up the half-open slots, rejected call %d", i+1)
		}
	}
	if cb.State() != "CLOSED" {
		t.Fatalf("successful trial calls must close the breaker, it is %s", cb.State())
	}
}
