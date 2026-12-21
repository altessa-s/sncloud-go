// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feed

import (
	"errors"
	"testing"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
)

// TestParseFrameRejectsMalformedPayloads pins that an open frame whose body is not a JSON object, and an event whose argument is
// not a JSON string, fail as malformed responses instead of being read as defaults or an empty argument.
func TestParseFrameRejectsMalformedPayloads(t *testing.T) {
	for _, raw := range []string{
		"0",
		"0not json",
		"0null",
		`42["x",null]`,
		`0{"pingInterval":"fast"}`,
		`0[1,2]`,
		`42["ServerMessage",{"code":"200"}]`,
		`42["to-do",17]`,
		`42["digest",["x"]]`,
	} {
		if f, err := parseFrame(raw); !errors.Is(err, domain.ErrMalformedResponse) {
			t.Errorf("parseFrame(%q) = (%+v, %v), want ErrMalformedResponse", raw, f, err)
		}
	}

	// A missing argument is still an event with an empty one.
	if f, err := parseFrame(`42["ratta_ping"]`); err != nil || f.kind != frameEvent || f.eventName != eventRattaPing || f.eventArg != "" {
		t.Fatalf("parseFrame without an argument = (%+v, %v)", f, err)
	}
}

// FuzzParseFrame feeds arbitrary text frames through the Engine.IO and Socket.IO parser and the announcement decoder. Neither may
// panic, an error is always a protocol error, and a decoded open frame keeps its heartbeat inside the accepted range.
func FuzzParseFrame(f *testing.F) {
	for _, seed := range []string{
		"",
		openFrame,
		"0{}",
		"0",
		"1",
		"40",
		"41",
		`44"bad namespace"`,
		`42["to-do","x"]`,
		`42["ratta_ping","Received"]`,
		`42["ServerMessage","{\"code\":\"200\",\"data\":[]}"]`,
		`42["digest","{\"code\":\"401\",\"msg\":\"token expired\"}"]`,
		`42["to-do",{"code":"200"}]`,
		"42nope",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		frame, err := parseFrame(raw)
		if err != nil {
			if _, ok := errors.AsType[domain.Error](err); !ok {
				t.Fatalf("parseFrame(%q) error %T is not a domain error", raw, err)
			}

			return
		}

		if frame.kind == frameOpen {
			lo, hi := minHeartbeatMS*time.Millisecond, maxHeartbeatMS*time.Millisecond
			if frame.interval < lo || frame.interval > hi || frame.timeout < lo || frame.timeout > hi {
				t.Fatalf("parseFrame(%q) heartbeat out of range: %+v", raw, frame)
			}
		}

		if frame.kind != frameEvent {
			return
		}

		if _, err := parseAnnouncement(frame.eventName, frame.eventArg); err != nil && !errors.Is(err, domain.ErrSessionExpired) {
			if _, ok := errors.AsType[domain.Error](err); !ok {
				t.Fatalf("parseAnnouncement(%q) error %T is not a domain error", raw, err)
			}
		}
	})
}
