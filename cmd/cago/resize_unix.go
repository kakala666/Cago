// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Resized signals each SIGWINCH, which the terminal sends when its size
// changes, until ctx is done.
func (terminal) Resized(ctx context.Context) <-chan struct{} {
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	out := make(chan struct{}, 1)
	go func() {
		defer signal.Stop(winch)
		for {
			select {
			case <-ctx.Done():
				return
			case <-winch:
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	return out
}
