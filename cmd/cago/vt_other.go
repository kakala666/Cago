// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

// enableVirtualTerminal is a no-op: Unix terminals interpret ANSI sequences.
func enableVirtualTerminal() {}
