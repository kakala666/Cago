// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"

	"github.com/kakala666/cago/internal/domain"
)

// CheckHost runs the Host Checks (`cago doctor`, and cagod at start-up).
func (s *Service) CheckHost(ctx context.Context) []domain.HostCheck {
	return s.d.Host.Check(ctx)
}

// HostCheckError reports that a Machine cannot run because the host failed a
// Host Check, e.g. the Runtime refusing to start without Cago's QEMU.
type HostCheckError struct {
	Check domain.HostCheck
}

func (e *HostCheckError) Error() string {
	return fmt.Sprintf("machines cannot run on this host: host check %s failed (%s %v); see cago doctor",
		e.Check.Name, e.Check.Reason, e.Check.Details)
}
