// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feed

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/porttest"
)

// reconnectClock wraps porttest.Clock so a test can move Now forward by hand, and makes the 5 s heartbeat sleep block until the context ends,
// so only reconnect waits are recorded in Delays.
type reconnectClock struct {
	porttest.Clock
	elapsed atomic.Int64
}

// Now returns the fake time plus the elapsed duration the test has added.
func (c *reconnectClock) Now() time.Time { return c.Clock.Now().Add(time.Duration(c.elapsed.Load())) }

// Sleep blocks until ctx ends when d is the 5 s heartbeat interval and otherwise records the delay in the fake clock.
func (c *reconnectClock) Sleep(ctx context.Context, d time.Duration) error {
	if d == 5*time.Second {
		<-ctx.Done()
		return ctx.Err()
	}

	return c.Clock.Sleep(ctx, d)
}

// TestWatchBackoffAfterBriefConnections pins that Watch backs off 300, 900 and 2700 ms after connections that drop at once, and starts
// again at 300 ms once a connection has lasted a minute.
func TestWatchBackoffAfterBriefConnections(t *testing.T) {
	clk := &reconnectClock{Time: time.Unix(1780000000, 0)}
	dialer := &porttest.SocketDialer{}
	// Heartbeat waits block separately, leaving only reconnect waits recorded.
	for range 4 {
		dialer.Steps = append(dialer.Steps, porttest.DialStep{Socket: porttest.NewSocket(openFrame, "40", "41")})
	}

	dialer.Steps = append(dialer.Steps, porttest.DialStep{Err: domain.ErrSessionExpired})
	f, _ := newTestFeed(domain.Official(), dialer, clk)
	f.policy.Jitter = 0
	connections := 0

	for ch, err := range f.Watch(t.Context()) {
		if err != nil && !errors.Is(err, domain.ErrSessionExpired) {
			t.Fatal(err)
		}

		if ch.Type == domain.ChangeConnected {
			connections++
			if connections == 4 {
				clk.elapsed.Add(int64(time.Minute))
			}
		}
	}

	want := []time.Duration{300 * time.Millisecond, 900 * time.Millisecond, 2700 * time.Millisecond, 300 * time.Millisecond}
	if got := clk.Delays(); !slices.Equal(got, want) {
		t.Fatalf("delays=%v, want %v", got, want)
	}
}
