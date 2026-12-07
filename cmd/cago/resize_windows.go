// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"time"
)

// resizePoll is how often the console's size is looked at.
const resizePoll = 200 * time.Millisecond

// Resized signals, until ctx is done, every resizePoll: Windows has no
// SIGWINCH, and its console reports a new size only as an input event,
// which reading it would take from the command's input. The caller sends a
// size only when it changed.
func (terminal) Resized(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		tick := time.NewTicker(resizePoll)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	return out
}
