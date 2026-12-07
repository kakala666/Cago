// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// Size is an amount of memory or disk, written with binary units (MiB, GiB, TiB).
type Size struct {
	bytes uint64
}

var sizeUnits = []struct {
	suffix string
	shift  uint
}{
	{"TiB", 40}, {"GiB", 30}, {"MiB", 20},
}

// SizeError reports an invalid size.
type SizeError struct {
	Input string
}

func (e *SizeError) Error() string {
	return fmt.Sprintf("invalid size %q: use a positive whole number with MiB, GiB or TiB", e.Input)
}

// ParseSize parses sizes such as "512MiB", "4GiB" or "1TiB".
func ParseSize(s string) (Size, error) {
	for _, u := range sizeUnits {
		digits, ok := strings.CutSuffix(s, u.suffix)
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(digits, 10, 64)
		if err != nil || n == 0 || n >= (1<<(64-u.shift)) || !isAll(digits, isDigit, 1, 20) {
			break
		}
		return Size{bytes: n << u.shift}, nil
	}
	return Size{}, &SizeError{Input: s}
}

// IsZeroSize reports whether s is a size of nothing, which ParseSize
// refuses: zeros, alone ("0") or with a unit ("0GiB"). A size written so is
// below the minimum, which Resources.Validate says better than SizeError.
func IsZeroSize(s string) bool {
	digits := s
	for _, u := range sizeUnits {
		if d, ok := strings.CutSuffix(s, u.suffix); ok {
			digits = d
			break
		}
	}
	return digits != "" && strings.Trim(digits, "0") == ""
}

// MiB returns a size of n mebibytes.
func MiB(n uint64) Size { return Size{bytes: n << 20} }

// Bytes returns the size in bytes.
func (s Size) Bytes() uint64 { return s.bytes }

// String formats the size with the largest exact binary unit.
func (s Size) String() string {
	for _, u := range sizeUnits {
		if s.bytes != 0 && s.bytes%(1<<u.shift) == 0 {
			return strconv.FormatUint(s.bytes>>u.shift, 10) + u.suffix
		}
	}
	return strconv.FormatUint(s.bytes, 10) + "B"
}

// Resources are the CPU, memory and disk of a Machine.
type Resources struct {
	CPUs   int
	Memory Size
	Disk   Size
}

// Minimums below which Debian plus an AI coding tool cannot run usefully.
const (
	minMemory = 1 << 30  // 1GiB
	minDisk   = 10 << 30 // 10GiB
)

// DefaultResources returns 4 CPUs, 4GiB of memory and a 100GiB (sparse) disk.
func DefaultResources() Resources {
	return Resources{CPUs: 4, Memory: Size{bytes: 4 << 30}, Disk: Size{bytes: 100 << 30}}
}

// ResourcesError reports invalid resources or an invalid change to them.
type ResourcesError struct {
	// Resource is the one at fault: ResourceCPUs, ResourceMemory or
	// ResourceDisk.
	Resource string
	Problem  string
	// Minimum is the least the Resource may be, as written in machine.yaml
	// ("1", "1GiB"), when it is below it.
	Minimum string
	// From and To are the disk sizes of a disk that would shrink.
	From, To Size
}

// Shrinks reports whether the error is a disk that would shrink.
func (e *ResourcesError) Shrinks() bool { return e.To.bytes != 0 }

// The resources, as a ResourcesError names them: as machine.yaml does.
const (
	ResourceCPUs   = "cpus"
	ResourceMemory = "memory"
	ResourceDisk   = "disk"
)

func (e *ResourcesError) Error() string { return "invalid resources: " + e.Problem }

// Validate checks the minimums.
func (r Resources) Validate() error {
	switch {
	case r.CPUs < 1:
		return &ResourcesError{Resource: ResourceCPUs, Problem: "at least 1 CPU is required", Minimum: "1"}
	case r.Memory.bytes < minMemory:
		return &ResourcesError{
			Resource: ResourceMemory, Problem: "at least 1GiB of memory is required", Minimum: Size{bytes: minMemory}.String(),
		}
	case r.Disk.bytes < minDisk:
		return &ResourcesError{
			Resource: ResourceDisk, Problem: "at least 10GiB of disk is required", Minimum: Size{bytes: minDisk}.String(),
		}
	}
	return nil
}

// ValidateResourceChange checks a change to an existing Machine's resources:
// the new values must be valid and the disk can only grow.
func ValidateResourceChange(before, after Resources) error {
	if err := after.Validate(); err != nil {
		return err
	}
	if after.Disk.bytes < before.Disk.bytes {
		return &ResourcesError{
			Resource: ResourceDisk, Problem: fmt.Sprintf("the disk can only grow (from %s, not down to %s)", before.Disk, after.Disk),
			From: before.Disk, To: after.Disk,
		}
	}
	return nil
}
