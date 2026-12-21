// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sncloud

import (
	"crypto/x509"
	"log/slog"
	"net/http"
	"reflect"
)

// options is read once by New. Optgen generates setters except the documented manual option.
//
//go:generate optgen generate --all-fields --string-setter plain --source-file $GOFILE
type options struct {
	endpoints Endpoints `optgen:"default=Official()"`
	// The pinned generator omits field documentation; keep the public setter manual
	// so the transport-policy contract survives regeneration.
	// roundTripper replaces the built-in transport. The built-in transport guards
	// against private and loopback addresses; supplying a transport takes over
	// that dial policy, including address protection and connection bounds.
	roundTripper http.RoundTripper `optgen:"manual"`
	// rootCAs is trusted instead of the system pool; the setter is manual for
	// the same reason as roundTripper's.
	rootCAs     *x509.CertPool `optgen:"manual"`
	logger      *slog.Logger   `optgen:"default=slog.Default()"`
	retryPolicy RetryPolicy    `optgen:"default=DefaultRetryPolicy()"`
}

// WithRoundTripper replaces the built-in transport in both the HTTP and
// WebSocket adapters; a nil value is ignored. The built-in transport blocks
// private, loopback, and link-local addresses unless [Endpoints].PrivateCloud
// is true. Supplying a transport takes over that dial policy, including
// address/SSRF protection, TLS settings, and connection bounds.
func WithRoundTripper(v http.RoundTripper) Option {
	return func(o *options) {
		switch rv := reflect.ValueOf(v); rv.Kind() {
		case reflect.Invalid:
			return
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
			if rv.IsNil() {
				return
			}
		default:
			// Value implementations have no nil state.
		}

		o.roundTripper = v
	}
}

// WithRootCAs trusts roots instead of the system pool, for a cloud whose
// certificate the host's own authority signed; a nil pool is ignored. It
// covers every HTTP call and the change-feed socket. A transport supplied
// with [WithRoundTripper] brings its own TLS and ignores roots.
func WithRootCAs(roots *x509.CertPool) Option {
	return func(o *options) {
		if roots != nil {
			o.rootCAs = roots
		}
	}
}
