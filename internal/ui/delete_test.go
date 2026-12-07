// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// withSecret creates the Machine work, with the Secret TOKEN.
func withSecret(t *testing.T, d *cagodtest.Cagod) {
	t.Helper()
	_, err := d.Client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.SetSecret(t.Context(), &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}},
		Name:  "TOKEN", Value: "s3cret",
	})
	assert.NilError(t, err)
}

func TestDeleteMachine(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})
	withSecret(t, d)

	err := s.Delete(t.Context(), "work")

	assert.NilError(t, err)
	list, err := s.List(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(list), 0)
	assert.DeepEqual(t, d.Secrets.All(), map[string]string{})
}

func TestDeleteMachine_NotFound(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.English), &picker{})

	err := s.Delete(t.Context(), "ghost")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.DeepEqual(t, *uiErr, ui.ServiceError{Code: "not-found", Message: "Machine ghost does not exist."})
}

// The configuration is deleted, but not the Secrets: the Machine is gone,
// and the user is told how to remove them.
func TestDeleteMachine_SecretsLeft(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	s := ui.NewMachineService(connect(t, d, i18n.Chinese), &picker{})
	withSecret(t, d)
	d.Secrets.Fail(errors.New("the keyring is locked"))

	err := s.Delete(t.Context(), "work")

	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "got %v", err)
	assert.Equal(t, uiErr.Code, ui.CodeSecretsLeft)
	assert.Assert(t, strings.HasPrefix(uiErr.Message, "机器 work 已删除，但它的机密没能清理"), uiErr.Message)
	assert.Assert(t, strings.Contains(uiErr.Message, "machine/work/"), uiErr.Message)
	list, err := s.List(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(list), 0)
}
