// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// IdentityRow is one Identity in a list of them, as a Machine's settings
// offer them to choose from.
type IdentityRow struct {
	Name string `json:"name"`
	// Description is free text for people, such as "公司账号"; empty when not set.
	Description string `json:"description"`
}

// IdentityService serves the Identities.
type IdentityService struct {
	b *Backend
}

// NewIdentityService returns the identity service on b.
func NewIdentityService(b *Backend) *IdentityService { return &IdentityService{b: b} }

// List lists the Identities, in cagod's order.
func (s *IdentityService) List(ctx context.Context) ([]IdentityRow, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.ListIdentities(ctx, &cagov1.ListIdentitiesRequest{})
	if err != nil {
		return nil, s.b.uiError(err)
	}
	rows := make([]IdentityRow, 0, len(resp.GetIdentities()))
	for _, id := range resp.GetIdentities() {
		rows = append(rows, IdentityRow{Name: id.GetName(), Description: id.GetDescription()})
	}
	return rows, nil
}
