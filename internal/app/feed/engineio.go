// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feed

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/altessa-s/sncloud-go/internal/domain"
)

const (
	// defaultPingIntervalMS is the ping interval in milliseconds when the server names none.
	defaultPingIntervalMS = 25000
	// defaultPingTimeoutMS is the ping timeout in milliseconds when the server names none.
	defaultPingTimeoutMS = 60000
	// minHeartbeatMS is the shortest heartbeat period in milliseconds that the feed accepts.
	minHeartbeatMS = 1000
	// maxHeartbeatMS is the longest heartbeat period in milliseconds that the feed accepts.
	maxHeartbeatMS = 300000

	// eventFiles is the socket event name of file changes.
	eventFiles = "ServerMessage"
	// eventTasks is the socket event name of task changes.
	eventTasks = "to-do"
	// eventDigests is the socket event name of digest changes.
	eventDigests = "digest"
	// eventRattaPing is the socket event name of the server keep-alive.
	eventRattaPing = "ratta_ping"

	// argPing is the argument of the keep-alive ping event.
	argPing = "ping"
	// argReceived is the argument of an acknowledgment.
	argReceived = "Received"
	// codeOK is the code of an announcement the feed accepts.
	codeOK = "200"
	// socketIOCode is the code of the rejection error raised when the server sends a Socket.IO error packet.
	socketIOCode = "socket.io"
)

// frameKind is the kind of a decoded Socket.IO frame.
type frameKind int

const (
	// frameIgnored is a frame the feed has no use for.
	frameIgnored frameKind = iota
	// frameOpen is the Engine.IO open frame.
	frameOpen
	// frameConnected is the Socket.IO connect frame.
	frameConnected
	// frameClosed is a close frame.
	frameClosed
	// frameEvent is an event frame.
	frameEvent
)

// parsedFrame is a decoded frame.
type parsedFrame struct {
	kind      frameKind
	interval  time.Duration
	timeout   time.Duration
	eventName string
	eventArg  string
}

// openPayload is the body of the Engine.IO open frame.
type openPayload struct {
	PingInterval *int `json:"pingInterval"`
	PingTimeout  *int `json:"pingTimeout"`
}

// eventEnvelope is the body of an event frame.
type eventEnvelope struct {
	Code *string `json:"code"`
	Msg  *string `json:"msg"`
}

// eventBatch is the list of items one event announces.
type eventBatch[T any] struct {
	Data []T `json:"data"`
}

// parseFrame decodes a single Engine.IO 3 / Socket.IO text frame by its leading
// packet type digits.
func parseFrame(raw string) (parsedFrame, error) {
	if raw == "" {
		return parsedFrame{kind: frameIgnored}, nil
	}

	rest := raw[1:]
	switch raw[0] {
	case '0':
		// json/v2 decodes null into a zero struct; the handshake must be an object.
		var open openPayload
		if err := json.Unmarshal([]byte(rest), &open); err != nil || jsontext.Value(rest).Kind() != '{' {
			return parsedFrame{}, &domain.MalformedResponseError{What: errNotOpenPayload}
		}

		iv := defaultPingIntervalMS
		if open.PingInterval != nil {
			iv = *open.PingInterval
		}

		to := defaultPingTimeoutMS
		if open.PingTimeout != nil {
			to = *open.PingTimeout
		}

		return parsedFrame{
			kind:     frameOpen,
			interval: time.Duration(clampMS(iv)) * time.Millisecond,
			timeout:  time.Duration(clampMS(to)) * time.Millisecond,
		}, nil
	case '1':
		return parsedFrame{kind: frameClosed}, nil
	case '4':
		if rest == "" {
			return parsedFrame{kind: frameIgnored}, nil
		}

		switch rest[0] {
		case '0':
			return parsedFrame{kind: frameConnected}, nil
		case '1':
			return parsedFrame{kind: frameClosed}, nil
		case '2':
			return parseSocketEvent(rest[1:])
		case '4':
			return parsedFrame{}, &domain.RejectedError{Code: socketIOCode, Message: rest[1:]}
		default:
			return parsedFrame{kind: frameIgnored}, nil
		}
	default:
		return parsedFrame{kind: frameIgnored}, nil
	}
}

const (
	// errNotSocketEvent is the reason given for a frame that is not a Socket.IO event.
	errNotSocketEvent = "a socket.io event that is not one"
	// errNotOpenPayload is the reason given for an Engine.IO open frame whose body is not its JSON handshake object.
	errNotOpenPayload = "an engine.io open frame without a JSON handshake"
	// errEventArgNotString is the reason given for a Socket.IO event whose argument is not a JSON string.
	errEventArgNotString = "a socket.io event argument that is not a string"
)

// parseSocketEvent decodes the body of a Socket.IO event frame.
func parseSocketEvent(body string) (parsedFrame, error) {
	idx := strings.IndexByte(body, '[')
	if idx < 0 {
		return parsedFrame{}, &domain.MalformedResponseError{What: errNotSocketEvent}
	}

	var elems []jsontext.Value
	if err := json.Unmarshal([]byte(body[idx:]), &elems); err != nil || len(elems) == 0 {
		return parsedFrame{}, &domain.MalformedResponseError{What: errNotSocketEvent}
	}

	var name string
	if err := json.Unmarshal(elems[0], &name); err != nil {
		return parsedFrame{}, &domain.MalformedResponseError{What: errNotSocketEvent}
	}

	var arg string
	if len(elems) > 1 {
		// json/v2 decodes null into an empty string; the argument must be a string.
		if err := json.Unmarshal(elems[1], &arg); err != nil || elems[1].Kind() != '"' {
			return parsedFrame{}, &domain.MalformedResponseError{What: errEventArgNotString}
		}
	}

	return parsedFrame{
		kind:      frameEvent,
		eventName: name,
		eventArg:  arg,
	}, nil
}

// formatEventPacket returns the bytes of a Socket.IO event with name and arg.
func formatEventPacket(name, arg string) ([]byte, error) {
	raw, err := json.Marshal([]string{name, arg})
	if err != nil {
		return nil, err
	}

	out := make([]byte, 0, len(raw)+len("42"))
	out = append(out, '4', '2')
	out = append(out, raw...)

	return out, nil
}

// parseAnnouncement turns the announcement arg of event name into a change, or nil when it announces nothing.
func parseAnnouncement(name, arg string) (*domain.Change, error) {
	if name != eventFiles && name != eventTasks && name != eventDigests {
		return nil, nil //nolint:nilnil // nil *Change signals an unannounced/heartbeat event.
	}

	arg = strings.TrimLeft(arg, " \t\r\n")
	if !strings.HasPrefix(arg, "{") {
		return nil, nil //nolint:nilnil // non-JSON string args like "true" or "Received" carry no change.
	}

	data := []byte(arg)

	var env eventEnvelope
	// Only a valid refusal may invalidate the session.
	if err := json.Unmarshal(data, &env); err != nil || env.Code == nil || *env.Code == "" {
		return nil, &domain.MalformedResponseError{What: "invalid announcement envelope"}
	}

	code := *env.Code
	if code != codeOK {
		var msg string
		if env.Msg != nil {
			msg = *env.Msg
		}

		if strings.Contains(strings.ToLower(msg), "token") {
			return nil, domain.ErrSessionExpired
		}

		return nil, &domain.RejectedError{Code: code, Message: msg}
	}

	switch name {
	case eventFiles:
		return decodeBatch(data, name, domain.ChangeFiles, func(c *domain.Change, v []domain.FileChange) { c.Files = v })
	case eventTasks:
		return decodeBatch(data, name, domain.ChangeTasks, func(c *domain.Change, v []domain.TaskChange) { c.Tasks = v })
	default:
		return decodeBatch(data, name, domain.ChangeDigests, func(c *domain.Change, v []domain.DigestChange) { c.Digests = v })
	}
}

// decodeBatch decodes the items of an announcement.
func decodeBatch[T any](
	data []byte,
	name string,
	typ domain.ChangeType,
	assign func(*domain.Change, []T),
) (*domain.Change, error) {
	var batch eventBatch[T]
	if err := json.Unmarshal(data, &batch); err != nil {
		return nil, &domain.MalformedResponseError{What: fmt.Sprintf("a %s announcement: %v", name, err)}
	}

	if batch.Data == nil {
		batch.Data = []T{}
	}

	out := &domain.Change{Type: typ}
	assign(out, batch.Data)

	return out, nil
}

// clampMS limits ms to the range the feed accepts.
func clampMS(ms int) int {
	return max(minHeartbeatMS, min(ms, maxHeartbeatMS))
}
