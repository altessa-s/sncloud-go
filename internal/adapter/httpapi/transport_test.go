// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package httpapi

import (
	"context"
	"io"
	"net/http"
	"testing"
)

// roundTripFunc lets a test supply a canned http.RoundTripper as a plain function, so no network is involved.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip calls f with r.
func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// newTestTransport returns a Transport built from c in private-cloud mode, so loopback test servers are reachable, and closes its idle
// connections when the test ends.
func newTestTransport(t *testing.T, c Config) *Transport {
	t.Helper()

	c.PrivateCloud = true
	tr := New(c)
	t.Cleanup(tr.CloseIdleConnections)

	return tr
}

// zeroReader is an endless reader that yields zero bytes, used to produce bodies of an exact size with io.LimitReader.
type zeroReader struct{}

// Read fills b with zeros and reports len(b) bytes read without ever failing.
func (zeroReader) Read(b []byte) (int, error) {
	clear(b)
	return len(b), nil
}

// trackBody wraps a reader as a response body and sets *closed on Close, so tests can assert the transport closed the body.
type trackBody struct {
	io.Reader
	closed *bool
}

// Close records the close in *closed.
func (b *trackBody) Close() error {
	*b.closed = true
	return nil
}

// countReader is an endless zero reader that adds every requested length to *n, so a test can see how many bytes a download consumed
// before it stopped.
type countReader struct{ n *int }

// Read zeroes p, adds len(p) to *n and reports a full read.
func (r *countReader) Read(p []byte) (int, error) {
	*r.n += len(p)
	clear(p)

	return len(p), nil
}

// contextBody is a response body whose Read blocks until ctx is done and then returns the context error, which models a stalled
// connection.
type contextBody struct{ ctx context.Context }

// Read blocks until ctx is done and returns ctx.Err().
func (b contextBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

// Close does nothing.
func (b contextBody) Close() error { return nil }

// errorReader fails every read with io.ErrUnexpectedEOF, which models a connection that breaks mid-body.
type errorReader struct{}

// Read returns io.ErrUnexpectedEOF without reading anything.
func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
