// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package platform holds what differs between host operating systems: where
// Cago keeps its data, how cagod is reached, and host settings Machines may
// follow (docs/ARCHITECTURE.md §2).
package platform

import (
	"errors"
	"os"
	"path"
	"runtime"
	"strings"
)

// Env is the part of the host environment the path rules depend on. Passing
// it explicitly lets every platform's rules be tested on any platform.
type Env struct {
	GOOS   string
	Home   string
	Getenv func(string) string
}

// CurrentEnv returns the running host's Env.
func CurrentEnv() (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	return Env{GOOS: runtime.GOOS, Home: home, Getenv: os.Getenv}, nil
}

// DataDir returns Cago's data directory: CAGO_HOME if set, otherwise
// %LOCALAPPDATA%\Cago on Windows, ~/Library/Application Support/Cago on macOS,
// and $XDG_DATA_HOME/cago (default ~/.local/share/cago) elsewhere.
func DataDir(e Env) (string, error) {
	if dir := e.Getenv("CAGO_HOME"); dir != "" {
		return dir, nil
	}
	if e.Home == "" {
		return "", errors.New("cannot determine the home directory")
	}
	switch e.GOOS {
	case "windows":
		if local := e.Getenv("LOCALAPPDATA"); local != "" {
			return join(e.GOOS, local, "Cago"), nil
		}
		return join(e.GOOS, e.Home, "AppData", "Local", "Cago"), nil
	case "darwin":
		return join(e.GOOS, e.Home, "Library", "Application Support", "Cago"), nil
	default:
		if xdg := e.Getenv("XDG_DATA_HOME"); xdg != "" {
			return join(e.GOOS, xdg, "cago"), nil
		}
		return join(e.GOOS, e.Home, ".local", "share", "cago"), nil
	}
}

// Endpoint is where cagod listens: a named pipe on Windows, a Unix socket elsewhere.
type Endpoint struct {
	Network string // "pipe" or "unix"
	Address string
}

// EndpointFor returns cagod's endpoint. On Windows there is one pipe per user;
// the listener must also restrict access to that user.
func EndpointFor(e Env, dataDir string) (Endpoint, error) {
	switch e.GOOS {
	case "windows":
		return Endpoint{Network: "pipe", Address: `\\.\pipe\cago-` + sanitize(e.Getenv("USERNAME"))}, nil
	case "darwin":
		return Endpoint{Network: "unix", Address: join(e.GOOS, dataDir, "cagod.sock")}, nil
	default:
		if run := e.Getenv("XDG_RUNTIME_DIR"); run != "" {
			return Endpoint{Network: "unix", Address: join(e.GOOS, run, "cago", "cagod.sock")}, nil
		}
		return Endpoint{Network: "unix", Address: join(e.GOOS, dataDir, "cagod.sock")}, nil
	}
}

// join joins path elements with goos's separator.
func join(goos string, elem ...string) string {
	if goos != "windows" {
		return path.Join(elem...)
	}
	parts := make([]string, 0, len(elem))
	for i, p := range elem {
		if i > 0 {
			p = strings.Trim(p, `\`)
		} else {
			p = strings.TrimRight(p, `\`)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, `\`)
}

// sanitize lowercases s and replaces anything but letters and digits with '-'.
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "user"
	}
	return b.String()
}
