// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// SecretStatus says which of a Machine's or an Identity's Secrets have a
// value. Values are never read back.
type SecretStatus struct {
	// Known is false when cagod cannot tell, being older than the UI: no
	// Secret is then known to be set or not, and Secrets is empty.
	Known bool `json:"known"`
	// Secrets are those its configuration declares, in order.
	Secrets []SecretState `json:"secrets"`
	// ProxyPassword is whether a Machine's proxy password has a value;
	// false for an Identity.
	ProxyPassword bool `json:"proxyPassword"`
}

// SecretState is whether a Secret has a value.
type SecretState struct {
	Name string `json:"name"`
	Set  bool   `json:"set"`
}

// SecretStatus says which of the named Machine's Secrets, and whether its
// proxy password, have a value. cagod reads it without the configuration's
// lock: after setting one, go by what setting it returned.
func (s *MachineService) SecretStatus(ctx context.Context, name string) (SecretStatus, error) {
	st, err := s.b.secretStatus(ctx, &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: name}}, name)
	if err != nil || !st.Known {
		return st, err
	}
	proxy, err := s.b.secretStatus(ctx, &cagov1.SecretScope{Owner: &cagov1.SecretScope_Proxy{Proxy: name}}, name)
	if err != nil {
		return SecretStatus{}, err
	}
	st.ProxyPassword = len(proxy.Secrets) > 0 && proxy.Secrets[0].Set
	return st, nil
}

// SecretStatus says which of the named Identity's Secrets have a value, as
// MachineService.SecretStatus.
func (s *IdentityService) SecretStatus(ctx context.Context, name string) (SecretStatus, error) {
	return s.b.secretStatus(ctx, &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: name}}, name)
}

func (b *Backend) secretStatus(ctx context.Context, scope *cagov1.SecretScope, subject string) (SecretStatus, error) {
	c, err := b.client(ctx)
	if err != nil {
		return SecretStatus{}, err
	}
	resp, err := c.GetSecretStatus(ctx, &cagov1.GetSecretStatusRequest{Scope: scope})
	if status.Code(err) == codes.Unimplemented {
		return SecretStatus{Known: false, Secrets: []SecretState{}}, nil
	}
	if err != nil {
		return SecretStatus{}, b.uiErrorAbout(err, subject)
	}
	st := SecretStatus{Known: true, Secrets: []SecretState{}}
	for _, secret := range resp.GetSecrets() {
		st.Secrets = append(st.Secrets, SecretState{Name: secret.GetName(), Set: secret.GetSet()})
	}
	return st, nil
}
