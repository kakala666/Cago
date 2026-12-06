// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package secrets

// reachSessionBus has nothing to reach: only Linux keeps Secrets over D-Bus.
func reachSessionBus() error { return nil }
