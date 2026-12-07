// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/version"
)

// The release workflow checks the packaged cago-ui with -version; it must
// answer without a window, a frontend or cagod.
func TestVersionIsReportedWithoutOpeningAWindow(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer

	code := run([]string{"-version"}, &stdout, &stderr)

	assert.Equal(t, code, 0)
	assert.Equal(t, stdout.String(), "cago-ui "+version.Version+"\n")
	assert.Equal(t, stderr.String(), "")
}
