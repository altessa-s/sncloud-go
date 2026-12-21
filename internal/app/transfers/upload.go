// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfers

import (
	"context"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

// UploadCalls names the two protocol calls around the byte transfer of an upload. The web and device protocols differ only here.
type UploadCalls struct {
	// Web sends both calls on the web channel instead of the device one.
	Web bool
	// ApplyPath is the call that reserves the storage slot.
	ApplyPath string
	// Apply is the body of the apply call.
	Apply any
	// FinishPath is the call that records the stored object as a file.
	FinishPath string
	// Finish builds the body of the finish call from the name storage gave the object.
	Finish func(stored string) any
}

// Upload runs apply, the byte transfer of o and finish under one credential pin, and decodes the finish answer into out (nil
// discards it). Apply, storage signing and finish must belong to one login, even if another goroutine logs out or switches
// accounts during the byte transfer, so a pin that changes in between fails the upload.
func (t *Transfers) Upload(
	ctx context.Context,
	ch port.Channel,
	s port.FileSession,
	host string,
	o Original,
	calls UploadCalls,
	out any,
	p port.Progress,
) error {
	pin := s.Pin()

	var slot UploadSlot
	if err := Authorized(ctx, ch, s, port.Call{Path: calls.ApplyPath, Web: calls.Web, Body: calls.Apply}, pin, &slot); err != nil {
		return err
	}

	if _, err := s.AccessToken(pin); err != nil {
		return err
	}

	stored, err := t.Send(ctx, o, slot, NewSigner(ch, s, slot.FileServer, pin), &FormServer{Host: host, Token: pinnedToken(s, pin)}, p)
	if err != nil {
		return err
	}

	finish := port.Call{Path: calls.FinishPath, Web: calls.Web, Changes: true, Body: calls.Finish(stored)}

	return Authorized(ctx, ch, s, finish, pin, out)
}

// pinnedToken returns the token source of a form upload: the access token of pin, which fails once the login it names is gone.
func pinnedToken(s port.FileSession, pin *domain.CredentialPin) func() (string, error) {
	return func() (string, error) { return s.AccessToken(pin) }
}
