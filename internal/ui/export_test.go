// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import "time"

// SetStorageDisks replaces how PlanStorageMove tries a rename and reads the
// free space (nil keeps the system's), and how long it measures, for tests
// of a move to another disk.
func (s *SettingsService) SetStorageDisks(rename func(from, to string) error, free func(dir string) (uint64, error), measure time.Duration) {
	if rename != nil {
		s.disks.rename = rename
	}
	if free != nil {
		s.disks.free = free
	}
	if measure != 0 {
		s.disks.measure = measure
	}
}
