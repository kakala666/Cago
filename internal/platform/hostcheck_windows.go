// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

func hostChecks(ctx context.Context) []domain.HostCheck {
	return []domain.HostCheck{CheckWHPX(ctx, probeWHPX)}
}
