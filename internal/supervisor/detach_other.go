// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package supervisor

import "os/exec"

// detach is needed on Windows only: elsewhere a stop signal reaches the
// supervisor alone.
func detach(*exec.Cmd) {}
