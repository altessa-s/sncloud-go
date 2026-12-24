// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package retry

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

// TestVirtualBackoffAndCancellation pins that persistent 503s stop after 3 attempts with 1200 ms of backoff on a virtual clock, and that
// cancelling during a wait returns context.Canceled.
func TestVirtualBackoffAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := domain.DefaultRetryPolicy()
		p.Jitter = 0
		start := time.Now()
		calls := 0
		last := &domain.HTTPError{Status: 503}

		err := Do(context.Background(), p, port.SystemClock{}, false, func() error {
			calls++
			return last
		})
		if err != last || calls != 3 || time.Since(start) != 1200*time.Millisecond {
			t.Fatal(calls, err, time.Since(start))
		}

		ctx, cancel := context.WithCancel(context.Background())

		done := make(chan error, 1)
		go func() { done <- Do(ctx, p, port.SystemClock{}, false, func() error { return last }) }()

		synctest.Wait()
		cancel()

		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}

// TestRateLimitWaitOnChanges pins that a data-changing call that gets a rate-limit error waits the 3 s Retry-After and then succeeds on
// the second attempt.
func TestRateLimitWaitOnChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := domain.DefaultRetryPolicy()
		start := time.Now()
		calls := 0

		err := Do(context.Background(), p, port.SystemClock{}, true, func() error {
			calls++
			if calls == 1 {
				return &domain.RateLimitedError{RetryAfter: 3, HasRetryAfter: true}
			}

			return nil
		})
		if err != nil || calls != 2 || time.Since(start) != 3*time.Second {
			t.Fatal(err, calls, time.Since(start))
		}
	})
}

// TestCancellationBeforeAndDuringAttempt pins that an already cancelled context never runs the attempt, and that cancelling inside an
// attempt that returns a transport error ends the retry loop with context.Canceled.
func TestCancellationBeforeAndDuringAttempt(t *testing.T) {
	p := domain.DefaultRetryPolicy()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := Do(ctx, p, port.SystemClock{}, false, func() error {
		t.Fatal("called after cancellation")
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	if err := Do(ctx, p, port.SystemClock{}, false, func() error {
		cancel()
		return &domain.TransportError{}
	}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// TestAttemptsAndRules pins HEAD's attempt counts on a virtual clock: MaxAttempts 0 and 1 make one attempt, a 4xx is
// not retried, a data-changing call does not retry a transport error, a zero BaseDelay still retries up to the cap, and
// a call that changes nothing honours Retry-After.
func TestAttemptsAndRules(t *testing.T) {
	retryAfter := &domain.RateLimitedError{RetryAfter: 2, HasRetryAfter: true}

	for _, tc := range []struct {
		name    string
		policy  func(p *domain.RetryPolicy)
		changes bool
		fail    error
		calls   int
		waited  time.Duration
	}{
		{"zero attempts", func(p *domain.RetryPolicy) { p.MaxAttempts = 0 }, false, &domain.HTTPError{Status: 503}, 1, 0},
		{"one attempt", func(p *domain.RetryPolicy) { p.MaxAttempts = 1 }, false, &domain.HTTPError{Status: 503}, 1, 0},
		{"client error", func(*domain.RetryPolicy) {}, false, &domain.HTTPError{Status: 404}, 1, 0},
		{"transport on a change", func(*domain.RetryPolicy) {}, true, &domain.TransportError{}, 1, 0},
		{"zero delay", func(p *domain.RetryPolicy) { p.BaseDelay = 0 }, false, &domain.HTTPError{Status: 503}, 3, 2 * time.Nanosecond},
		{"retry after", func(p *domain.RetryPolicy) { p.MaxAttempts = 2 }, false, retryAfter, 2, 2 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := domain.DefaultRetryPolicy()
				p.Jitter = 0
				tc.policy(&p)

				start := time.Now()
				calls := 0

				err := Do(context.Background(), p, port.SystemClock{}, tc.changes, func() error {
					calls++
					return tc.fail
				})
				if err != tc.fail || calls != tc.calls || time.Since(start) != tc.waited {
					t.Fatal(err, calls, time.Since(start))
				}
			})
		})
	}
}
