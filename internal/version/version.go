// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package version holds the Cago version, injected at build time via -ldflags.
package version

// Version is the Cago version. Release builds override it with
// -ldflags "-X github.com/kakala666/cago/internal/version.Version=<version>".
var Version = "0.0.0-dev"
