// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"slices"
)

// Port is a TCP/UDP port number in 1..65535.
type Port struct {
	n uint16
}

// PortError reports an out-of-range port number.
type PortError struct {
	Input int
}

func (e *PortError) Error() string {
	return fmt.Sprintf("invalid port %d: must be 1-65535", e.Input)
}

// ParsePort validates a port number.
func ParsePort(n int) (Port, error) {
	if n < 1 || n > 65535 {
		return Port{}, &PortError{Input: n}
	}
	return Port{n: uint16(n)}, nil
}

// Number returns the port number.
func (p Port) Number() uint16 { return p.n }

// PortForward is a manually configured Port Forward. Automatic forwards are
// discovered at run time and are not part of the configuration.
type PortForward struct {
	Guest Port
	Host  Port
	LAN   bool // listen on all host interfaces instead of 127.0.0.1 only
}

// NewPortForward builds a Port Forward; hostPort 0 means "same as guestPort".
func NewPortForward(guestPort, hostPort int, lan bool) (PortForward, error) {
	if hostPort == 0 {
		hostPort = guestPort
	}
	guest, err := ParsePort(guestPort)
	if err != nil {
		return PortForward{}, err
	}
	host, err := ParsePort(hostPort)
	if err != nil {
		return PortForward{}, err
	}
	return PortForward{Guest: guest, Host: host, LAN: lan}, nil
}

// PortForwardConflictError reports two Port Forwards claiming the same host port.
type PortForwardConflictError struct {
	HostPort Port
	// Index is the Port Forward's, from 0, and Other the earlier one's
	// with the same host port.
	Index, Other int
}

func (e *PortForwardConflictError) Error() string {
	return fmt.Sprintf("host port %d is used by more than one port forward", e.HostPort.n)
}

// ValidatePortForwards checks that no two Port Forwards use the same host port.
// A LAN forward also occupies the port on 127.0.0.1, so local and LAN conflict too.
func ValidatePortForwards(forwards []PortForward) error {
	used := map[uint16]int{}
	for i, pf := range forwards {
		if first, ok := used[pf.Host.n]; ok {
			return &PortForwardConflictError{HostPort: pf.Host, Index: i, Other: first}
		}
		used[pf.Host.n] = i
	}
	return nil
}

// HostAccess is the set of host ports a Machine may reach (see GLOSSARY.md).
type HostAccess struct {
	ports []Port
}

// NewHostAccess validates, de-duplicates and sorts the given host ports.
func NewHostAccess(ports []int) (HostAccess, error) {
	var nums []uint16
	for _, n := range ports {
		p, err := ParsePort(n)
		if err != nil {
			return HostAccess{}, err
		}
		nums = append(nums, p.n)
	}
	slices.Sort(nums)
	nums = slices.Compact(nums)
	access := HostAccess{}
	for _, n := range nums {
		access.ports = append(access.ports, Port{n: n})
	}
	return access, nil
}

// Ports returns the allowed host ports in ascending order.
func (a HostAccess) Ports() []Port { return slices.Clone(a.ports) }
