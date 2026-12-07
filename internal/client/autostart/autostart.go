// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package autostart starts the Installation's cagod in the background, for
// client.Ensure. Only the entry points in cmd/ use it (docs/ARCHITECTURE.md
// §2): internal/cli and internal/ui are handed it, or a connection.
package autostart

import (
	"context"
	"os"
	"path/filepath"

	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/platform"
)

// Start starts the cagod beside this executable in the background. It
// inherits the environment, CAGO_HOME included, so it serves the same
// Installation; its output is appended to cagod.log in the configuration
// directory.
func Start(context.Context) (client.Cagod, error) {
	env, err := platform.CurrentEnv()
	if err != nil {
		return client.Cagod{}, err
	}
	configDir, err := platform.ConfigDir(env)
	if err != nil {
		return client.Cagod{}, err
	}
	d := client.Cagod{Log: platform.CagodLog(configDir)}
	exe, err := os.Executable()
	if err != nil {
		return d, err
	}
	// Not the caller's directory, which cagod would otherwise keep in use.
	d.Exited, err = platform.StartDetached(filepath.Join(filepath.Dir(exe), platform.ExeName("cagod")), configDir, d.Log)
	return d, err
}

// PIDFile is where the Installation's cagod records its process ID; empty if
// the configuration directory is not known.
func PIDFile() string {
	env, err := platform.CurrentEnv()
	if err != nil {
		return ""
	}
	configDir, err := platform.ConfigDir(env)
	if err != nil {
		return ""
	}
	return platform.CagodPIDFile(configDir)
}
