// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package session

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/altessa-s/sncloud-go/internal/app/channel"
	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
	"github.com/altessa-s/sncloud-go/internal/porttest"
)

// ctx is the background context that tests pass to Session calls that need one.
var ctx = context.Background()

// challenge returns the transport step that answers the randomCode request with a fixed salt and timestamp, the first call of every password login.
func challenge() porttest.Step {
	return porttest.OK(`"randomCode":"tOiJKwhW","timestamp":1773336349503`)
}

// setup returns a Session for the official host with a client ID already stored, plus the scripted transport that replays steps and the
// in-memory secret store, so tests can inspect both.
func setup(steps ...porttest.Step) (*Session, *porttest.Transport, *porttest.Secrets) {
	tr := &porttest.Transport{Steps: steps}
	store := &porttest.Secrets{}
	// The in-memory store cannot fail.
	_ = store.Keep("00000000-0000-4000-8000-000000000001", domain.ClientID)
	clock := &porttest.Clock{Time: time.Unix(2000, 0)}
	ch := channel.New(domain.Official(), tr, clock, domain.DefaultRetryPolicy())

	return New(ch, store, clock), tr, store
}

// login logs s in with a fixed email and password and fails the test unless the outcome is LoggedIn.
func login(t *testing.T, s *Session) {
	t.Helper()

	if out, err := s.LogIn(ctx, " a@example.com ", "correct horse", nil); err != nil || out != domain.LoggedIn {
		t.Fatalf("%s %v", out, err)
	}
}

// body decodes the JSON request body of r into a map so tests can check individual fields.
func body(t *testing.T, r port.Request) map[string]any {
	t.Helper()

	var b map[string]any
	if err := json.Unmarshal(r.Body, &b); err != nil {
		t.Fatal(err)
	}

	return b
}

// held returns a step that blocks until released and then plays reply, together with a channel that closes when the request arrives and one
// that releases it, so a test can act while a request is in flight.
func held(reply porttest.Step) (porttest.Step, <-chan struct{}, chan<- struct{}) {
	arrived := make(chan struct{})
	release := make(chan struct{})

	return porttest.Step{Run: func(ctx context.Context, r port.Request) (port.Response, error) {
		close(arrived)

		select {
		case <-release:
			return reply.Response, reply.Err
		case <-ctx.Done():
			return port.Response{}, ctx.Err()
		}
	}}, arrived, release
}

// failingStore wraps the in-memory store and returns failure from the reads, writes or removals of the secret kinds named in read, write
// and remove, so tests can see how the session reacts to a broken keychain.
type failingStore struct {
	*porttest.Secrets
	read, write, remove domain.Secret
	failure             error
}

// Secret returns failure when k is the read key and otherwise reads from the wrapped store.
func (s *failingStore) Secret(k domain.Secret) (string, error) {
	if k == s.read {
		return "", s.failure
	}

	return s.Secrets.Secret(k)
}

// Keep returns failure without storing when k is the write key and otherwise stores v in the wrapped store.
func (s *failingStore) Keep(v string, k domain.Secret) error {
	if k == s.write {
		return s.failure
	}

	return s.Secrets.Keep(v, k)
}

// Discard always removes k from the wrapped store, then returns failure when k is the remove key, so a failed removal still deletes the value.
func (s *failingStore) Discard(k domain.Secret) error {
	// The embedded in-memory store cannot fail; this double injects its own error below.
	_ = s.Secrets.Discard(k)
	if k == s.remove {
		return s.failure
	}

	return nil
}
