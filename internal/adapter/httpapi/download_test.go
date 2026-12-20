// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

// TestRefusesADeclaredLength pins that a response declaring a Content-Length above the request limit fails with OversizedResponseError
// carrying the declared size.
func TestRefusesADeclaredLength(t *testing.T) {
	tr := newTestTransport(t, Config{RoundTripper: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    200,
			Header:        make(http.Header),
			ContentLength: 2000,
			Body:          io.NopCloser(strings.NewReader("")),
		}, nil
	})})
	_, err := tr.Download(context.Background(), port.Request{URL: "https://synthetic.invalid", Limit: 1024})

	var over *domain.OversizedResponseError
	if !errors.As(err, &over) || over.Bytes != 2000 {
		t.Fatal(err)
	}
}

// TestStopsAnUndeclaredOverrun pins that a body of unknown length is cut off one byte past the limit, returns ErrOversizedResponse and
// leaves no partial file at the destination.
func TestStopsAnUndeclaredOverrun(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "partial")

	var read int

	tr := newTestTransport(t, Config{RoundTripper: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    200,
			Header:        make(http.Header),
			ContentLength: -1,
			Body:          io.NopCloser(&countReader{n: &read}),
		}, nil
	})})

	_, err := tr.Download(context.Background(), port.Request{URL: "https://synthetic.invalid", Dest: dest, Limit: 1024})
	if !errors.Is(err, domain.ErrOversizedResponse) || read != 1025 {
		t.Fatal(err, read)
	}

	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("partial file survived", err)
	}
}

// TestDownloadReadFailureRemovesPartialFile pins that a body read error mid-download is reported as ErrTransport and the partial
// destination file is removed.
func TestDownloadReadFailureRemovesPartialFile(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "partial")

	tr := newTestTransport(t, Config{RoundTripper: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    200,
			Header:        make(http.Header),
			ContentLength: -1,
			Body:          io.NopCloser(errorReader{}),
		}, nil
	})})
	if _, err := tr.Download(context.Background(), port.Request{URL: "https://synthetic.invalid", Dest: dest}); !errors.Is(err, domain.ErrTransport) {
		t.Fatal(err)
	}

	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("partial file survived")
	}
}

// TestCeilingRule pins the size-limit rule over written and declared lengths: a body within the limit passes, and either a declared
// length or an undeclared body above the limit yields ErrOversizedResponse.
func TestCeilingRule(t *testing.T) {
	for _, tc := range []struct {
		written, expected int64
		over              bool
	}{
		{50, -1, false},
		{100, 100, false},
		{10, 101, true},
		{101, -1, true},
	} {
		tr := newTestTransport(t, Config{RoundTripper: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    200,
				Header:        make(http.Header),
				ContentLength: tc.expected,
				Body:          io.NopCloser(io.LimitReader(zeroReader{}, tc.written)),
			}, nil
		})})

		out, err := tr.Download(context.Background(), port.Request{URL: "https://synthetic.invalid", Limit: 100})
		if out.File != "" {
			if err := os.Remove(out.File); err != nil {
				t.Fatal(err)
			}
		}

		if errors.Is(err, domain.ErrOversizedResponse) != tc.over || !tc.over && err != nil {
			t.Fatal(tc, err)
		}
	}
}

// TestDownloadWriteErrorStaysLocal pins that a failure writing the destination file surfaces as an *os.PathError and is not classified
// as ErrTransport.
func TestDownloadWriteErrorStaysLocal(t *testing.T) {
	// A read-only file gives a deterministic write failure on every platform.
	dst, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()

	_, err = copyDownload(t.Context(), dst, strings.NewReader("synthetic"))
	if _, ok := errors.AsType[*os.PathError](err); !ok || errors.Is(err, domain.ErrTransport) {
		t.Fatalf("destination write = %v", err)
	}
}

// TestDownloadPanicRemovesDestination pins that a panic in the progress callback propagates to the caller and still removes the
// partially written destination file.
func TestDownloadPanicRemovesDestination(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "download")
	tr := newTestTransport(t, Config{RoundTripper: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: 1, Body: io.NopCloser(strings.NewReader("x"))}, nil
	})})

	func() {
		defer func() {
			if got := recover(); got != "progress" {
				t.Fatalf("callback panic = %v", got)
			}
		}()

		_, _ = tr.Download(t.Context(), port.Request{
			URL: "https://synthetic.invalid", Dest: dest,
			Progress: func(int64, int64) { panic("progress") },
		})
	}()

	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial file survived callback panic: %v", err)
	}
}
