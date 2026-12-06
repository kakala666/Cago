// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

// hostChecks: Windows shares Mounts without virtiofsd, so it ignores the
// virtiofsd probe.
func hostChecks(ctx context.Context, _ func(context.Context) error) []domain.HostCheck {
	return []domain.HostCheck{CheckWHPX(ctx, probeWHPX)}
}
