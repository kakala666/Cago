// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// Created is a new Machine or Identity: its name, and the version of its
// configuration, to edit it from ("" from an older cagod).
type Created struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Create creates a Machine from its whole configuration, the machine.yaml
// text the new-machine wizard filled in, in one step: an invalid one
// creates nothing, and fails with the field and the line it is about, as
// SaveConfig does. Its Secrets and proxy password are set afterwards.
func (s *MachineService) Create(ctx context.Context, text string) (Created, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return Created{}, err
	}
	local, localErr := config.ParseMachine([]byte(text))
	resp, err := c.CreateMachine(ctx, &cagov1.CreateMachineRequest{Yaml: text})
	if err != nil {
		subject := local.Name.String()
		if code, field := reason.Code(err); code == "not-found" && field == "identity" && local.Identity != nil {
			subject = local.Identity.String()
		}
		return Created{}, withLine(s.b.uiErrorAbout(err, subject), text, localErr)
	}
	return Created{Name: resp.GetMachine().GetName(), Version: resp.GetVersion()}, nil
}

// Create creates an Identity from its whole configuration, an
// identity.yaml text, in one step: an invalid one creates nothing, and
// fails with the field and the line it is about. Its Secrets are set
// afterwards.
func (s *IdentityService) Create(ctx context.Context, text string) (Created, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return Created{}, err
	}
	local, localErr := config.ParseIdentity([]byte(text))
	resp, err := c.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: text})
	if err != nil {
		return Created{}, withLine(s.b.uiErrorAbout(err, local.Name.String()), text, localErr)
	}
	return Created{Name: local.Name.String(), Version: resp.GetVersion()}, nil
}
