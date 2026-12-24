// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package channel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

// TestReadsTheEnvelope pins that Open maps each errorCode in a failed envelope to the same error kind as domain.FromEnvelope, including
// an unknown code.
func TestReadsTheEnvelope(t *testing.T) {
	for _, code := range []string{"E0712", "E0019", "E0322", "E0078", "unknown"} {
		err := Open([]byte(`{"success":false,"errorCode":"`+code+`"}`), nil)
		if domain.KindOf(err) != domain.KindOf(domain.FromEnvelope(code, "")) {
			t.Fatal(code, err)
		}
	}
}

// TestRefusesNonJSON pins that HTML, truncated JSON, null, an array and an empty body all give ErrMalformedResponse without echoing the
// body into the error text.
func TestRefusesNonJSON(t *testing.T) {
	for _, b := range []string{"<html>secret</html>", `{"token":"secret"`, "null", "[]", ""} {
		err := Open([]byte(b), nil)
		if !errors.Is(err, domain.ErrMalformedResponse) || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
}

// TestReadsAMissingSuccess pins that an envelope with no success field is a success unless it carries an errorCode, and that
// success:"Y" is accepted.
func TestReadsAMissingSuccess(t *testing.T) {
	if err := Open([]byte(`{"token":"synthetic"}`), nil); err != nil {
		t.Fatal(err)
	}

	if err := Open([]byte(`{"errorCode":"E0712"}`), nil); !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatal(err)
	}

	if err := Open([]byte(`{"success":"Y"}`), nil); err != nil {
		t.Fatal(err)
	}
}

// TestDescribesWithoutQuoting pins that Shape reports only the kind and byte size of a body, such as "empty, 0 bytes", and never quotes it.
func TestDescribesWithoutQuoting(t *testing.T) {
	if got := Shape([]byte(`{"token":"jwt`)); got != "JSON of another shape, 13 bytes" {
		t.Fatal(got)
	}

	if Shape(nil) != "empty, 0 bytes" {
		t.Fatal(Shape(nil))
	}
}

// TestHTTPEnvelopePrecedence pins that for 409, 500, 429 and 401 the HTTP status decides the error kind even when the body carries a
// different errorCode.
func TestHTTPEnvelopePrecedence(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{409, domain.ErrSyncLocked},
		{500, domain.ErrHTTP},
		{429, domain.ErrRateLimited},
		{401, domain.ErrSessionExpired},
	} {
		err := explained(domain.FromHTTP(tc.status, "/x", "", time.Time{}), []byte(`{"success":false,"errorCode":"E0078"}`))
		if !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
}

// TestMalformedPayloadAndUnencodableBody pins that a body that cannot be JSON-encoded fails before anything is sent, and that a token of
// the wrong type gives ErrMalformedResponse without leaking its value.
func TestMalformedPayloadAndUnencodableBody(t *testing.T) {
	c, tr := makeChannel()
	if err := c.Call(context.Background(), port.Call{Path: "x", Body: make(chan int)}, nil); err == nil || len(tr.Calls()) != 0 {
		t.Fatal(err)
	}

	var out struct {
		Token int `json:"token"`
	}
	if err := Open([]byte(`{"success":true,"token":"synthetic-secret"}`), &out); !errors.Is(err, domain.ErrMalformedResponse) ||
		strings.Contains(err.Error(), "synthetic-secret") {
		t.Fatal(err)
	}
}

// TestStrictJSONEnvelope pins that Open rejects a duplicate key and invalid UTF-8, and does not match a key whose case differs from the
// struct tag.
func TestStrictJSONEnvelope(t *testing.T) {
	for _, data := range []string{
		`{"success":true,"success":false}`,
		"{\"success\":true,\"token\":\"\xff\"}",
	} {
		if err := Open([]byte(data), nil); !errors.Is(err, domain.ErrMalformedResponse) {
			t.Fatalf("invalid JSON accepted: %v", err)
		}
	}

	var out struct {
		Token string `json:"token"`
	}
	if err := Open([]byte(`{"success":true,"Token":"synthetic"}`), &out); err != nil || out.Token != "" {
		t.Fatalf("wrong-case key matched: %+v, %v", out, err)
	}
}
