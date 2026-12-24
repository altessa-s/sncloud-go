// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package retry drives the pure retry policy with a cancellable clock.
package retry

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"

	coreretry "github.com/altessa-s/go-atlas-core/retry"
)

// repeatToAttempt turns the core loop's zero-based repeat into the policy's one-based number of the attempt that follows it:
// repeat 0 comes after the first attempt failed, so the attempt it waits for is the second.
const repeatToAttempt = 2

// Do runs op until it succeeds or p stops it, and returns the original final failure. The loop is go-atlas-core's; p supplies the
// attempt cap, the rule and the waits. A context that is already done never runs op, and one that ends during an attempt or a wait
// returns its own error: cancellation is never retried. The core reads a zero wait as "stop", so a policy whose delay is
// zero, such as BaseDelay 0, waits one nanosecond on clock between attempts instead of none.
func Do(ctx context.Context, p domain.RetryPolicy, clock port.Clock, changes bool, op func() error) error {
	return coreretry.Do(ctx, func(ctx context.Context) error {
		err := op()
		if err != nil && ctx.Err() != nil {
			// The caller asked to stop; its reason replaces whatever op saw. The rule below never repeats a context error.
			return ctx.Err()
		}

		return err
	},
		// MaxAttempts counts the first try; the core counts repeats, and a negative count there means no cap.
		coreretry.WithMaxAttempts(max(1, p.MaxAttempts)-1),
		coreretry.WithClock(clock),
		coreretry.WithShouldRetry(func(err error) bool {
			return ctx.Err() == nil && p.ShouldRetry(err, changes)
		}),
		coreretry.WithNextDelay(func(repeat int, err error) time.Duration {
			var after *float64
			if rate, ok := errors.AsType[*domain.RateLimitedError](err); ok && rate.HasRetryAfter {
				after = &rate.RetryAfter
			}

			// The core also treats a zero wait as "stop", so a policy without delays waits the shortest step instead.
			return max(p.Delay(repeat+repeatToAttempt, after, Jitter()), time.Nanosecond)
		}),
	)
}

// Jitter maps cryptographic entropy to the policy's symmetric unit interval [-1, 1].
func Jitter() float64 {
	var b [8]byte

	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails since Go 1.24.

	return float64(binary.LittleEndian.Uint64(b[:]))/float64(math.MaxUint64)*2 - 1
}
