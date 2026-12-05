// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform_test

import (
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/platform"
)

func env(goos, home string, vars map[string]string) platform.Env {
	return platform.Env{GOOS: goos, Home: home, Getenv: func(k string) string { return vars[k] }}
}

func TestDataDir(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  platform.Env
		want string
	}{
		{"windows", env("windows", `C:\Users\me`, map[string]string{"LOCALAPPDATA": `C:\Users\me\AppData\Local`}), `C:\Users\me\AppData\Local\Cago`},
		{"windows without LOCALAPPDATA", env("windows", `C:\Users\me`, nil), `C:\Users\me\AppData\Local\Cago`},
		{"macos", env("darwin", "/Users/me", nil), "/Users/me/Library/Application Support/Cago"},
		{"linux with XDG", env("linux", "/home/me", map[string]string{"XDG_DATA_HOME": "/data/me"}), "/data/me/cago"},
		{"linux default", env("linux", "/home/me", nil), "/home/me/.local/share/cago"},
		{"CAGO_HOME overrides", env("windows", `C:\Users\me`, map[string]string{"CAGO_HOME": `D:\cago`}), `D:\cago`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := platform.DataDir(tt.env)
			assert.NilError(t, err)
			assert.Equal(t, got, tt.want)
		})
	}
	_, err := platform.DataDir(env("linux", "", nil))
	assert.ErrorContains(t, err, "home")
}

func TestEndpoint(t *testing.T) {
	t.Parallel()
	ep, err := platform.EndpointFor(env("windows", `C:\Users\me`, map[string]string{"USERNAME": "Me Two"}), `C:\data`)
	assert.NilError(t, err)
	assert.Equal(t, ep.Network, "pipe")
	assert.Equal(t, ep.Address, `\\.\pipe\cago-me-two`, "one pipe per user")

	ep, err = platform.EndpointFor(env("linux", "/home/me", map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000"}), "/home/me/.local/share/cago")
	assert.NilError(t, err)
	assert.DeepEqual(t, ep, platform.Endpoint{Network: "unix", Address: "/run/user/1000/cago/cagod.sock"})

	ep, err = platform.EndpointFor(env("darwin", "/Users/me", nil), "/Users/me/Library/Application Support/Cago")
	assert.NilError(t, err)
	assert.Equal(t, ep.Address, "/Users/me/Library/Application Support/Cago/cagod.sock")
}
