// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package session

import (
	"github.com/altessa-s/sncloud-go/internal/domain"
)

// appEquipment is the equipment code of the official app; browser logins use a different one.
const appEquipment = 2

// Login methods distinguish phone numbers from email addresses.
const (
	phoneLogin = 1
	emailLogin = 2
)

// challengeRequest is the body of the challenge call. The app distinguishes explicit null from an omitted field, so these pointers
// deliberately have no omitempty tag, including the unused browser identity.
type challengeRequest struct {
	Account     string `json:"account"`
	CountryCode *int   `json:"countryCode"`
}

// loginRequest is the request body of a password login.
type loginRequest struct {
	Account     string `json:"account"`
	Password    string `json:"password"`
	CountryCode *int   `json:"countryCode"`
	// Timestamp echoes both the challenge's value and its JSON scalar type.
	Timestamp domain.WireEcho `json:"timestamp"`
	Equipment int             `json:"equipment"`
	// LoginMethod must be numeric: 1 for phone, 2 for email.
	LoginMethod int     `json:"loginMethod"`
	EquipmentNo *string `json:"equipmentNo"`
	Browser     *string `json:"browser"`
	Language    string  `json:"language"`
	Devices     string  `json:"devices"`
}

// mailCodeRequest is the request body that asks for a mail code.
type mailCodeRequest struct {
	Email    string `json:"email"`
	Language string `json:"language"`
}

// checkCodeRequest is the request body that checks a mail code.
type checkCodeRequest struct {
	Code string `json:"validCode"`
	Key  string `json:"validCodeKey"`
}

// codeLoginRequest is the request body of a login with a code.
type codeLoginRequest struct {
	// CountryCode and Telephone remain explicit nulls for emailed-code login.
	CountryCode *int    `json:"countryCode"`
	Telephone   *string `json:"telephone"`
	Equipment   int     `json:"equipment"`
	Code        string  `json:"validCode"`
	Key         string  `json:"validCodeKey"`
	Devices     string  `json:"devices"`
	Email       string  `json:"email"`
}
