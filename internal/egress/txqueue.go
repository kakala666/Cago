// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"context"

	"github.com/containers/gvisor-tap-vsock/pkg/tap"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

// txQueue stands between the stack and the switch: frames to the Machine
// wait in it for QEMU's connection, so that writing one never blocks the
// stack's users (the forwarders, TCP), as the switch's own write to QEMU
// does when QEMU stops reading. When the queue is full, the frame is dropped
// and counted, as a network card drops it.
type txQueue struct {
	frames chan []byte
	stats  *forwarderStats
	log    *rateLog
}

func newTxQueue(ctx context.Context, sw *tap.Switch, size int, stats *forwarderStats, log *rateLog) *txQueue {
	q := &txQueue{frames: make(chan []byte, size), stats: stats, log: log}
	go func() {
		for {
			select {
			case frame := <-q.frames:
				pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{Payload: buffer.MakeWithData(frame)})
				sw.DeliverNetworkPacket(0, pkt)
				pkt.DecRef()
			case <-ctx.Done():
				return
			}
		}
	}()
	return q
}

// DeliverNetworkPacket queues a copy of pkt's frame; the stack keeps pkt.
func (q *txQueue) DeliverNetworkPacket(_ tcpip.NetworkProtocolNumber, pkt *stack.PacketBuffer) {
	select {
	case q.frames <- pkt.ToView().AsSlice():
	default:
		q.stats.framesDropped.Add(1)
		q.log.warn("frames-dropped", nil, "dropped a frame to the Machine: QEMU is not reading (%d so far)", q.stats.framesDropped.Load())
	}
}
