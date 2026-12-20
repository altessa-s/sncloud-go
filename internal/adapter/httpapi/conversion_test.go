// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package httpapi

import (
	"testing"
	"time"
)

// TestConversionUsesProcessingBudget pins that metadata requests pick the client pool matching the upload flag and that the upload and
// in-memory transports get their own response-header timeouts (5 minutes and 1 minute).
func TestConversionUsesProcessingBudget(t *testing.T) {
	tr := New(Config{})
	defer tr.CloseIdleConnections()

	if tr.metadataClient(false) != tr.client || tr.metadataClient(true) != tr.upload {
		t.Fatal("wrong metadata pool")
	}

	if tr.upBase.ResponseHeaderTimeout != 5*time.Minute || tr.memBase.ResponseHeaderTimeout != time.Minute {
		t.Fatal("wrong header budgets")
	}
}
