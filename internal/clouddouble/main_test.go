// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package clouddouble

import (
	"testing"

	"github.com/altessa-s/sncloud-go/internal/testutil"
)

// TestMain runs the package tests through testutil.Main, which fails the run if a test leaves a goroutine behind.
func TestMain(m *testing.M) { testutil.Main(m, nil) }
