// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/domain"
)

// StorageMove is what moving the storage to a folder would do, for the user
// to confirm first.
type StorageMove struct {
	// From is where the storage is now; To, the folder it would go to.
	From string `json:"from"`
	To   string `json:"to"`
	// Planned: cagod said what the move does, in SameDisk, Size and
	// Measured; a cagod older than that cannot.
	Planned bool `json:"planned"`
	// SameDisk: the storage would be renamed, which is done at once;
	// otherwise it is copied, which takes as long as Size needs.
	SameDisk bool `json:"sameDisk"`
	// Size is how many bytes a copy writes, if Measured: the sizes of the
	// files, not the space they take (a copy fills sparse files).
	Size int64 `json:"size"`
	// Measured: Size is known. Measuring gives up on what it cannot read,
	// and after a while.
	Measured bool `json:"measured"`
}

// Reasons cagod refuses a folder to move the storage to, for a plan and a
// move alike.
const (
	// CodeStorageSame: the storage is already there.
	CodeStorageSame = string(domain.StorageMoveSame)
	// CodeStorageInside: the folder is inside the storage's.
	CodeStorageInside = string(domain.StorageMoveInside)
	// CodeStorageOccupied: the folder already holds a storage's lima or
	// images, which a move does not overwrite.
	CodeStorageOccupied = string(domain.StorageMoveOccupied)
	// CodeStorageReadOnly: the folder cannot be written to.
	CodeStorageReadOnly = string(domain.StorageMoveReadOnly)
	// CodeStorageNoSpace: the copy would not fit on the folder's disk.
	CodeStorageNoSpace = string(domain.StorageMoveNoSpace)
)

// PlanStorageMove says what moving the storage to dir would do, as cagod
// plans it without doing it: whether it is renamed (the same disk) or
// copied, and then how much. cagod refuses dir as it would refuse the move.
// Canceling ctx stops the measuring. From a cagod older than plans, the
// plan only says from where to where.
func (s *SettingsService) PlanStorageMove(ctx context.Context, dir string) (StorageMove, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return StorageMove{}, err
	}
	plan, err := c.PlanStorageMove(ctx, &cagov1.PlanStorageMoveRequest{Dir: dir})
	if status.Code(err) == codes.Unimplemented {
		current, err := s.Get(ctx)
		if err != nil {
			return StorageMove{}, err
		}
		return StorageMove{From: current.StorageDir, To: dir}, nil
	}
	if err != nil {
		return StorageMove{}, s.b.uiError(err)
	}
	return StorageMove{
		From: plan.GetFrom(), To: plan.GetTo(), Planned: true,
		SameDisk: plan.GetSameDisk(), Size: plan.GetSize(), Measured: plan.GetMeasured(),
	}, nil
}
