// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"context"
	"sync"
)

// guestQueueLen is how many writes to the Machine a forwarder holds while
// QEMU does not read.
const guestQueueLen = 256

// guestQueue holds one forwarder's writes to the Machine (UDP datagrams,
// echo replies), done one at a time by its own goroutine. Writing to the
// stack waits while QEMU does not read (the switch writes to QEMU's
// connection in line, which keeps TCP's backpressure), so only that
// goroutine waits: whoever queues a write never does. A write that does not
// fit is dropped.
type guestQueue struct {
	writes chan func()
}

// newGuestQueue starts the queue's goroutine, which stops when ctx ends;
// wg counts it.
func newGuestQueue(ctx context.Context, wg *sync.WaitGroup) *guestQueue {
	q := &guestQueue{writes: make(chan func(), guestQueueLen)}
	wg.Go(func() {
		for {
			select {
			case write := <-q.writes:
				write()
			case <-ctx.Done():
				return
			}
		}
	})
	return q
}

// push queues write, or reports that it does not fit.
func (q *guestQueue) push(write func()) bool {
	select {
	case q.writes <- write:
		return true
	default:
		return false
	}
}
