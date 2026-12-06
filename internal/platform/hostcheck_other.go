// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package platform

import (
	"context"

	"github.com/kakala666/cago/internal/domain"
)

// hostChecks: the Windows and macOS checks are not written yet.
func hostChecks(context.Context) []domain.HostCheck { return nil }
