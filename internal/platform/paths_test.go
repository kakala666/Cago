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

func TestNamespace(t *testing.T) {
	t.Parallel()
	win := map[string]string{"LOCALAPPDATA": `C:\Users\me\AppData\Local`}
	ns := func(goos string, vars map[string]string) string {
		t.Helper()
		got, err := platform.Namespace(env(goos, `C:\Users\me`, vars))
		assert.NilError(t, err)
		return got
	}

	// The default data directory keeps the plain name, set or not.
	assert.Equal(t, ns("windows", win), "cago")
	win["CAGO_HOME"] = `c:\users\ME\AppData\Local\Cago\`
	assert.Equal(t, ns("windows", win), "cago", "Windows paths compare case-insensitively")

	// Any other data directory is a separate Installation with its own name.
	a := ns("windows", map[string]string{"CAGO_HOME": `E:\tmp\Cago\e2e`})
	b := ns("windows", map[string]string{"CAGO_HOME": `E:\tmp\Cago\second`})
	assert.Assert(t, a != "cago" && b != "cago" && a != b, "%s %s", a, b)
	assert.Equal(t, a, ns("windows", map[string]string{"CAGO_HOME": `e:\TMP\cago\e2e`}), "stable")
	assert.Assert(t, len(a) == len("cago-")+8 && a[:5] == "cago-", a)
}

func TestEndpointIsPerInstallation(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"USERNAME": "me", "CAGO_HOME": `E:\tmp\Cago\e2e`}
	e := env("windows", `C:\Users\me`, vars)
	ns, err := platform.Namespace(e)
	assert.NilError(t, err)
	ep, err := platform.EndpointFor(e, `E:\tmp\Cago\e2e`)
	assert.NilError(t, err)
	assert.Equal(t, ep.Address, `\\.\pipe\`+ns+"-me")

	vars = map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000", "CAGO_HOME": "/tmp/cago-e2e"}
	e = env("linux", "/home/me", vars)
	ns, err = platform.Namespace(e)
	assert.NilError(t, err)
	ep, err = platform.EndpointFor(e, "/tmp/cago-e2e")
	assert.NilError(t, err)
	assert.Equal(t, ep.Address, "/run/user/1000/"+ns+"/cagod.sock")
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
