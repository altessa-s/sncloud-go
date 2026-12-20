// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package porttest

import (
	"testing"

	"github.com/altessa-s/sncloud-go/internal/testutil"
)

// TestMain runs the package tests through testutil.Main, which also fails an otherwise passing run if a goroutine stays blocked.
func TestMain(m *testing.M) { testutil.Main(m, nil) }
