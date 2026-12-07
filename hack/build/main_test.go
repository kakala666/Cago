// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestCommandsGetTheVersionWhenOneIsGiven(t *testing.T) {
	t.Parallel()
	assert.DeepEqual(t, commandFlags("linux", "cagod", "1.2.3"), goFlags{
		Args: []string{"-ldflags=-X github.com/kakala666/cago/internal/version.Version=1.2.3"},
	})
	assert.DeepEqual(t, commandFlags("windows", "cago", ""), goFlags{})
}

// The desktop UI is a release build of Wails: no developer tools, no console
// window on Windows, and on Linux GTK through cgo. Its ldflags carry the
// version too: a second -ldflags would replace the first.
func TestTheDesktopUIIsAReleaseBuild(t *testing.T) {
	t.Parallel()
	assert.DeepEqual(t, commandFlags("windows", "cago-ui", "1.2.3"), goFlags{
		Args: []string{"-tags=production", "-ldflags=-X github.com/kakala666/cago/internal/version.Version=1.2.3 -H windowsgui"},
		Env:  []string{"CGO_ENABLED=0"},
	})
	assert.DeepEqual(t, commandFlags("linux", "cago-ui", ""), goFlags{
		Args: []string{"-tags=production"},
		Env:  []string{"CGO_ENABLED=1"},
	})
}
