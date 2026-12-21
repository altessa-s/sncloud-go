// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package session

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"

	"github.com/altessa-s/sncloud-go/internal/domain"
	"github.com/altessa-s/sncloud-go/internal/port"
)

// loginStep is one login attempt as it moves from the challenge to the token exchange. The headers and epoch are taken under the
// lock that claims the attempt, so every call of the attempt carries the same browser conversation.
type loginStep struct {
	// attempt is the number that claimed the session; a later login or Forget supersedes it.
	attempt uint64
	// epoch is the channel conversation this attempt started.
	epoch uint64
	// headers are the app headers both calls send.
	headers port.Header
	// account is the trimmed account name.
	account string
	// countryCode marks a phone login; nil is an email login.
	countryCode *int
}

// loginChallenge is the single-use password salt and the timestamp the login call must echo.
type loginChallenge struct {
	RandomCode *string         `json:"randomCode"`
	Timestamp  domain.WireEcho `json:"timestamp"`
}

// LogIn never stores or logs the password; only its salted digest leaves the
// process. Go strings cannot be reliably erased from memory. CountryCode
// distinguishes a phone login; nil is encoded as the app's explicit null.
func (s *Session) LogIn(ctx context.Context, account, password string, countryCode *int) (domain.LoginOutcome, error) {
	account = strings.TrimSpace(account)
	if account == "" || password == "" {
		return "", domain.ErrInvalidCredentials
	}

	step, err := s.beginLogin(account, countryCode)
	if err != nil {
		return "", err
	}

	salt, id, err := s.fetchChallenge(ctx, step)
	if err != nil {
		return "", err
	}

	return s.exchangeAndStore(ctx, step, password, salt, id)
}

// beginLogin claims a new login attempt under the lock. It supersedes in-flight logins before any I/O and discards their browser
// conversation in the same critical section, so old cookies cannot reach this login.
func (s *Session) beginLogin(account string, countryCode *int) (loginStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.attempt++
	s.pending = nil
	step := loginStep{attempt: s.attempt, epoch: s.channel.Forget(), account: account, countryCode: countryCode}

	headers, err := s.appHeaders("", false)
	if err != nil {
		return loginStep{}, err
	}

	step.headers = headers

	return step, nil
}

// fetchChallenge asks for the password salt of step, then checks under the lock that no newer login or Forget took the session
// during the call, and reads the device identity the login call names.
func (s *Session) fetchChallenge(ctx context.Context, step loginStep) (loginChallenge, domain.DeviceIdentity, error) {
	var c loginChallenge

	err := s.channel.Call(ctx, port.Call{
		Path:   domain.PathRandomCode,
		Body:   challengeRequest{Account: step.account, CountryCode: step.countryCode},
		Header: step.headers,
		Epoch:  &step.epoch,
	}, &c)
	if err != nil {
		return loginChallenge{}, domain.DeviceIdentity{}, err
	}

	s.mu.Lock()
	// Network calls release the lock: a newer login or Forget may now own it.
	if step.attempt != s.attempt {
		s.mu.Unlock()
		return loginChallenge{}, domain.DeviceIdentity{}, domain.ErrNotLoggedIn
	}

	id, err := s.identity()
	s.mu.Unlock()

	if err != nil {
		return loginChallenge{}, domain.DeviceIdentity{}, err
	}

	if c.RandomCode == nil {
		return loginChallenge{}, domain.DeviceIdentity{}, &domain.MalformedResponseError{What: "challenge has no randomCode"}
	}

	if _, marshalErr := json.Marshal(c.Timestamp); marshalErr != nil {
		return loginChallenge{}, domain.DeviceIdentity{}, &domain.MalformedResponseError{What: "challenge has no timestamp"}
	}

	return c, id, nil
}

// exchangeAndStore sends the salted password digest for step and keeps the token it returns. A verification demand leaves the
// attempt pending on the same conversation instead; a newer login or Forget during the call wins over either answer.
func (s *Session) exchangeAndStore(
	ctx context.Context,
	step loginStep,
	password string,
	salt loginChallenge,
	id domain.DeviceIdentity,
) (domain.LoginOutcome, error) {
	method := emailLogin
	if step.countryCode != nil {
		method = phoneLogin
	}

	body := loginRequest{
		Account:     step.account,
		Password:    domain.PasswordDigest(password, *salt.RandomCode),
		CountryCode: step.countryCode,
		Timestamp:   salt.Timestamp,
		Equipment:   appEquipment,
		LoginMethod: method,
		Language:    domain.Language,
		Devices:     id.Platform,
	}

	var answer struct {
		Token string `json:"token"`
	}

	err := s.channel.Call(ctx, port.Call{Path: domain.PathLogin, Body: body, Header: step.headers, Epoch: &step.epoch, Changes: true}, &answer)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Network calls release the lock: a newer login or Forget may now own it.
	if step.attempt != s.attempt {
		return "", domain.ErrNotLoggedIn
	}

	if errors.Is(err, domain.ErrVerificationRequired) {
		// Verification continues this challenge and its browser conversation;
		// resetting the epoch here would invalidate the emailed-code exchange.
		s.pending = &pending{attempt: step.attempt, epoch: step.epoch, account: step.account}
		return domain.VerificationRequired, nil
	}

	if err != nil {
		return "", err
	}

	if err := s.keep(answer.Token, step.account, step.attempt); err != nil {
		return "", err
	}

	return domain.LoggedIn, nil
}
