// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sncloud_test

import (
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/altessa-s/sncloud-go/internal/porttest"

	sncloud "github.com/altessa-s/sncloud-go"
)

// TestNewValidation pins that New rejects a nil or typed-nil store and a malformed private endpoint, and accepts a nil
// round tripper and logger.
func TestNewValidation(t *testing.T) {
	if _, err := sncloud.New(nil); err == nil {
		t.Fatal("nil store")
	}

	var typed *porttest.Secrets
	if _, err := sncloud.New(typed); err == nil {
		t.Fatal("typed nil store")
	}

	if _, err := sncloud.New(&porttest.Secrets{}, sncloud.WithEndpoints(sncloud.PrivateCloud("bad", false))); err == nil {
		t.Fatal("bad endpoint")
	}

	var rt http.RoundTripper
	if c, err := sncloud.New(
		&porttest.Secrets{},
		sncloud.WithRoundTripper(rt),
		sncloud.WithLogger(nil),
		sncloud.WithRetryPolicy(sncloud.DefaultRetryPolicy()),
	); err != nil {
		t.Fatal(err)
	} else {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRootCAsTrustsTheHostAuthority pins that WithRootCAs lets the client reach a TLS cloud signed by the given pool, that a nil
// pool leaves an earlier one in place, and that a client on the system pool refuses the same server before any request arrives.
func TestRootCAsTrustsTheHostAuthority(t *testing.T) {
	var hits atomic.Int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "no", http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)

	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())

	endpoints := sncloud.WithEndpoints(sncloud.PrivateCloud(srv.URL, false))
	noRetry := sncloud.WithRetryPolicy(sncloud.RetryPolicy{MaxAttempts: 1})

	untrusted, err := sncloud.New(&porttest.Secrets{}, endpoints, noRetry)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := untrusted.LogIn(t.Context(), "user@example.com", "secret", nil); !errors.Is(err, sncloud.ErrTransport) || hits.Load() != 0 {
		t.Fatalf("system pool LogIn = %v after %d requests, want a transport error before any", err, hits.Load())
	}

	trusted, err := sncloud.New(&porttest.Secrets{}, endpoints, noRetry, sncloud.WithRootCAs(pool), sncloud.WithRootCAs(nil))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := trusted.LogIn(t.Context(), "user@example.com", "secret", nil); errors.Is(err, sncloud.ErrTransport) || hits.Load() == 0 {
		t.Fatalf("trusted LogIn = %v after %d requests, want the server to answer", err, hits.Load())
	}
}
