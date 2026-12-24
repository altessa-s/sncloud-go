// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package domain

import (
	"testing"
)

// TestPinsTheSecretNames pins the secret-store key names AccessToken, Account and ClientID, which stored secrets depend on.
func TestPinsTheSecretNames(t *testing.T) {
	if AccessToken != "accessToken" || Account != "account" || ClientID != "clientID" {
		t.Fatal("store keys changed")
	}
}

// TestPinsTheLogCategory pins the log category value "supernote".
func TestPinsTheLogCategory(t *testing.T) {
	if LogCategory != "supernote" {
		t.Fatal(LogCategory)
	}
}

// TestDeviceIdentitySpellings pins the equipment number, header, socket type and channel spellings built from a device identity,
// and that an empty platform gets a default and the client ID is lowercased.
func TestDeviceIdentitySpellings(t *testing.T) {
	d := NewDeviceIdentity("LINUX", "ABC-DEF")
	if EquipmentNo(d) != "LINUX-abc-def" || EquipmentHeader(d) != "LINUX_abc-def" || SocketType(d) != "LINUXabc-def" || Channel(d, "token", "123") != "token_LINUXabc-def_123" {
		t.Fatalf("identity spellings: %+v", d)
	}

	if d := NewDeviceIdentity("", "ABC"); d.Platform == "" || d.ClientID != "abc" {
		t.Fatalf("default identity: %+v", d)
	}
}
