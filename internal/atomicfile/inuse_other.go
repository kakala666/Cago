// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package atomicfile

// inUse reports whether err means another handle holds the file, which never
// stops a rename or an open outside Windows.
func inUse(error) bool { return false }
