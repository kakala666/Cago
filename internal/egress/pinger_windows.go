// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package egress

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi            = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho2   = iphlpapi.NewProc("IcmpSendEcho2")
)

const (
	ipSuccess     = 0     // IP_SUCCESS
	ipReqTimedOut = 11010 // IP_REQ_TIMED_OUT
)

// icmpEchoReply is ICMP_ECHO_REPLY; Go lays it out as C does on both 32-
// and 64-bit Windows.
type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr // into the reply buffer
	Options       struct {
		TTL, TOS, Flags, OptionsSize uint8
		OptionsData                  uintptr
	}
}

// hostPinger sends echo requests with IcmpSendEcho2 (the IP Helper API),
// which, unlike a raw socket, needs no administrator rights.
type hostPinger struct{}

func (hostPinger) Echo(ctx context.Context, dst netip.Addr, data []byte) ([]byte, error) {
	timeout := pingTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = time.Until(deadline)
	}
	if timeout < time.Millisecond {
		return nil, context.DeadlineExceeded
	}
	h, _, err := procIcmpCreateFile.Call()
	if windows.Handle(h) == windows.InvalidHandle {
		return nil, fmt.Errorf("IcmpCreateFile: %w", err)
	}
	defer procIcmpCloseHandle.Call(h) //nolint:errcheck // nothing to do if closing fails

	request := data
	if len(request) == 0 {
		request = []byte{0} // a valid pointer; its size is still 0
	}
	// The reply buffer holds a reply, its data, 8 bytes more for an ICMP
	// error and an IO_STATUS_BLOCK; uint64s keep it aligned.
	size := int(unsafe.Sizeof(icmpEchoReply{})) + len(data) + 8 + 16
	words := make([]uint64, (size+7)/8)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), len(words)*8)
	to := dst.As4()
	n, _, err := procIcmpSendEcho2.Call(h, 0, 0, 0,
		uintptr(binary.LittleEndian.Uint32(to[:])), // IPAddr: the address's bytes in order
		uintptr(unsafe.Pointer(&request[0])), uintptr(len(data)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(timeout.Milliseconds()))
	if n == 0 {
		if errno, ok := errors.AsType[syscall.Errno](err); ok {
			if errno == ipReqTimedOut {
				return nil, context.DeadlineExceeded
			}
			if icmpErr := icmpErrorForStatus(uint32(errno), [4]byte{}); icmpErr != nil {
				return nil, icmpErr // the network's answer, with no reply to say who gave it
			}
		}
		return nil, fmt.Errorf("IcmpSendEcho2: %w", err)
	}
	reply := (*icmpEchoReply)(unsafe.Pointer(&buf[0]))
	if reply.Status != ipSuccess {
		if reply.Status == ipReqTimedOut {
			return nil, context.DeadlineExceeded
		}
		var from [4]byte
		binary.LittleEndian.PutUint32(from[:], reply.Address) // the address's bytes in order
		if icmpErr := icmpErrorForStatus(reply.Status, from); icmpErr != nil {
			return nil, icmpErr
		}
		return nil, fmt.Errorf("IcmpSendEcho2: status %d", reply.Status)
	}
	start := reply.Data - uintptr(unsafe.Pointer(&buf[0]))
	end := start + uintptr(reply.DataSize)
	if reply.DataSize == 0 {
		return []byte{}, nil
	}
	if start > uintptr(len(buf)) || end > uintptr(len(buf)) {
		return nil, fmt.Errorf("IcmpSendEcho2: reply data out of the buffer")
	}
	return append([]byte(nil), buf[start:end]...), nil
}
