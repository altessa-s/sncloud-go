// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package tasks implements the to-do list and task protocol use cases.
//
// Three server behaviors shape the client:
//   - Task updates overwrite title, detail, status, importance, due and
//     completion timestamps, links and list whether omitted or present, so
//     Update sends the complete Task read from All.
//   - Listings are always read whole from the first page. The server also
//     offers a delta since a nextSyncToken, and this client does not ask for
//     it, for two reasons. A task's or a list's delete removes the row, so a
//     delta never shows a deletion and a full listing is needed anyway. And
//     in service images before 26.10.09 the delta's filter was an
//     unparenthesized OR that matched other accounts' rows, which carry no
//     userId to tell them apart by; the protocol names no server version, so
//     a client cannot know which filter it is talking to.
//   - Single-list GET/DELETE and task DELETE interpolate caller identifiers
//     directly into the URL path, so identifiers are restricted to single-segment
//     ASCII tokens before building the path.
package tasks

import (
	"context"
	"errors"
	"fmt"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

const (
	// pageSize requests 500 rows per page rather than the server's default 20 so
	// most accounts fit on one page, minimizing offset drift when a concurrent
	// edit moves an entry to the end of the modification-time order.
	pageSize = "500"
	// defaultPageMax is the most pages a listing reads before it stops.
	defaultPageMax = 10000
	// methodPost is the HTTP POST method.
	methodPost = "POST"
	// methodPut is the HTTP PUT method.
	methodPut = "PUT"
	// methodGet is the HTTP GET method.
	methodGet = "GET"
	// methodDelete is the HTTP DELETE method.
	methodDelete = "DELETE"
)

// Session supplies credentials and app headers without coupling to the session implementation.
type Session interface {
	Pin() *domain.CredentialPin
	AccessToken(expected *domain.CredentialPin) (string, error)
	AppHeaders(token string, withChannel bool) (port.Header, error)
	Invalidate(refused string)
}

// Client operates on to-do lists and tasks over the app API host.
type Client struct {
	channel port.Channel
	session Session
	clock   port.Clock
	pageMax int
}

// New constructs a to-do client sharing the session's protocol channel and clock.
func New(ch port.Channel, s Session, clock port.Clock) *Client {
	return &Client{
		channel: ch,
		session: s,
		clock:   clock,
		pageMax: defaultPageMax,
	}
}

// call sends one request to path and decodes the answer into out.
func (c *Client) call(ctx context.Context, path, method string, body any, changes bool, out any) error {
	return c.callPinned(ctx, path, method, body, changes, nil, out)
}

// deleteAt validates id, then deletes the resource at path/id. The check runs first so an identifier never reaches the URL path
// unvalidated; a delete changes data, so only an explicit rate limit is retried.
func (c *Client) deleteAt(ctx context.Context, path, id string) error {
	if err := domain.ValidateTaskID(id); err != nil {
		return err
	}

	return c.call(ctx, path+"/"+id, methodDelete, nil, true, nil)
}

// callPinned sends one request to path with the credentials in pin and decodes the answer into out.
func (c *Client) callPinned(ctx context.Context, path, method string, body any, changes bool, pin *domain.CredentialPin, out any) error {
	// A logout during header construction must invalidate this request before dispatch.
	epoch := c.channel.Epoch()

	token, headers, err := c.credentials(pin)
	if err != nil {
		return err
	}

	req := port.Call{Path: path, Method: method, Epoch: &epoch, Token: token, Changes: changes, Header: headers, Body: body}
	if err := c.channel.Call(ctx, req, out); err != nil {
		if errors.Is(err, domain.ErrSessionExpired) {
			c.session.Invalidate(token)
		}

		return err
	}

	return nil
}

// credentials returns the access token and the headers for a call, checking that the session still matches pin.
func (c *Client) credentials(pin *domain.CredentialPin) (string, port.Header, error) {
	token, err := c.session.AccessToken(pin)
	if err != nil {
		return "", nil, err
	}
	// Including channel tags mutations with this installation's identity so the
	// Socket.IO change feed suppresses self-originated echoes.
	headers, err := c.session.AppHeaders(token, true)
	if err != nil {
		return "", nil, err
	}

	return token, headers, nil
}

// pagedRows is a page answer that exposes its rows and the next page token.
type pagedRows[T any] interface {
	rows() ([]domain.Marked[T], *string)
	pageRequest(token string) any
	itemID(T) string
}

// fetchPaged reads every page of path and returns all rows.
func fetchPaged[T any, Ans pagedRows[T]](c *Client, ctx context.Context, path string) ([]T, error) {
	pin := c.session.Pin()

	var (
		all   []domain.Marked[T]
		token string
		zero  Ans
	)

	seen := make(map[string]struct{})

	for range c.pageMax {
		var ans Ans
		if err := c.callPinned(ctx, path, methodPost, zero.pageRequest(token), false, pin, &ans); err != nil {
			return nil, err
		}

		rows, next := ans.rows()

		all = append(all, rows...)
		if next == nil || *next == "" {
			// Concurrent edits move a modified item to a later page; keeping the
			// last occurrence retains its freshest state.
			all = domain.UniqueLast(all, func(r domain.Marked[T]) string { return zero.itemID(r.Value) })
			return domain.LiveValues(all), nil
		}

		if _, dup := seen[*next]; dup {
			return nil, &domain.MalformedResponseError{What: fmt.Sprintf("the to-do listing named page %s twice", *next)}
		}

		seen[*next] = struct{}{}
		token = *next
	}

	return nil, &domain.MalformedResponseError{What: fmt.Sprintf("the to-do listing ran past %d pages", c.pageMax)}
}

var _ port.TaskService = (*Client)(nil)
