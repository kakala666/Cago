// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

// CheckHost runs the Host Checks (`cago doctor`, and cagod at start-up).
func (s *Service) CheckHost(ctx context.Context) []domain.HostCheck {
	return s.d.Host.Check(ctx)
}
