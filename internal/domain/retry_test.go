// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package domain

import (
	"math"
	"testing"
	"time"
)

// TestRetriesTransientFailures pins which errors DefaultRetryPolicy retries: transport and 5xx errors for reads only,
// rate limiting for reads and changes, and never credential, rejected or 4xx errors.
func TestRetriesTransientFailures(t *testing.T) {
	p := DefaultRetryPolicy()
	for _, tc := range []struct {
		err          error
		read, change bool
	}{
		{&TransportError{}, true, false},
		{&HTTPError{Status: 503}, true, false},
		{&RateLimitedError{}, true, true},
		{ErrInvalidCredentials, false, false},
		{&RejectedError{}, false, false},
		{&HTTPError{Status: 400}, false, false},
	} {
		if p.ShouldRetry(tc.err, false) != tc.read || p.ShouldRetry(tc.err, true) != tc.change {
			t.Fatal(tc)
		}
	}
}

// TestHonoursRetryAfter pins that Delay uses a server Retry-After hint and caps it at MaxDelay, even for 3600 or 1e300 seconds.
func TestHonoursRetryAfter(t *testing.T) {
	p := DefaultRetryPolicy()
	for _, tc := range []struct {
		n    float64
		want time.Duration
	}{
		{3, 3 * time.Second},
		{3600, p.MaxDelay},
		{1e300, p.MaxDelay},
	} {
		if got := p.Delay(2, &tc.n, 0); got != tc.want {
			t.Fatal(got)
		}
	}

	if p.Delay(3, nil, 0) != 900*time.Millisecond {
		t.Fatal("backoff")
	}
}

// TestClampsAnAbsurdRetryAfter pins that an infinite Retry-After or a very high attempt count never gives a delay above MaxDelay,
// and that FromHTTP drops an infinite Retry-After.
func TestClampsAnAbsurdRetryAfter(t *testing.T) {
	p := DefaultRetryPolicy()

	inf := math.Inf(1)
	if p.Delay(2, &inf, 0) > p.MaxDelay || p.Delay(60, nil, 1) > p.MaxDelay {
		t.Fatal("unbounded wait")
	}

	e := FromHTTP(429, "/", "inf", time.Time{}).(*RateLimitedError)
	if e.HasRetryAfter {
		t.Fatal(e)
	}
}

// TestNonfiniteJitter pins that a NaN jitter makes Delay fall back to MaxDelay instead of an undefined wait.
func TestNonfiniteJitter(t *testing.T) {
	p := DefaultRetryPolicy()

	p.Jitter = math.NaN()
	if p.Delay(2, nil, 0) != p.MaxDelay {
		t.Fatal("NaN delay")
	}
}

// TestRetryDurationCeiling pins that Delay never exceeds a MaxDelay that float64 cannot represent exactly,
// and returns BaseDelay for an attempt number below the first retry.
func TestRetryDurationCeiling(t *testing.T) {
	p := DefaultRetryPolicy()
	// This integer rounds up when represented as a float64.
	p.MaxDelay = 1<<60 - 1

	hint := float64(1e20)
	for _, after := range []*float64{nil, &hint} {
		if got := p.Delay(100, after, 1); got != p.MaxDelay {
			t.Errorf("delay = %d, want %d", got, p.MaxDelay)
		}
	}

	if got := p.Delay(math.MinInt, nil, 0); got != p.BaseDelay {
		t.Errorf("delay before first retry = %v", got)
	}

	zero := 0.0
	if got := p.Delay(2, &zero, 0); got != p.BaseDelay {
		t.Errorf("zero Retry-After = %v", got)
	}
}
