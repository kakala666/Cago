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

// HostLocale is the host's language and time zone, what a Machine that
// follows the host gets; either is the zero value when the host's is not
// known.
func (s *Service) HostLocale() domain.Locale {
	return domain.Locale{Language: s.d.Host.Language(), Timezone: s.d.Host.Timezone()}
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

// SecretStoreError reports that the host credential store, where Secrets are
// kept, cannot be reached: Check is the Host Check it fails, e.g. no Secret
// Service on Linux. Cago never falls back to plain files (ADR-0007).
type SecretStoreError struct {
	Check domain.HostCheck
}

func (e *SecretStoreError) Error() string {
	return fmt.Sprintf("the host credential store cannot be reached: host check %s failed (%s %v); see cago doctor",
		e.Check.Name, e.Check.Reason, e.Check.Details)
}
