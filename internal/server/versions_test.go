// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// assertChanged checks err is the refusal of a save from an old version.
func assertChanged(t *testing.T, err error, kind, name string) {
	t.Helper()
	assert.Assert(t, err != nil, "saved over a change")
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.Aborted)
	assert.Equal(t, info.GetReason(), "config-changed")
	assert.Equal(t, info.GetMetadata()["kind"], kind)
	assert.Equal(t, info.GetMetadata()["name"], name)
}

func TestApplyMachineConfig_ChecksTheVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	v1 := got.GetVersion()
	assert.Assert(t, v1 != "")

	edited := strings.Replace(got.GetYaml(), "cpus: 4", "cpus: 2", 1)
	applied, err := e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: edited, Version: v1})
	assert.NilError(t, err)
	assert.Assert(t, applied.GetVersion() != v1)

	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml(), Version: v1})
	assertChanged(t, err, "machine", "work")

	// A Secret set meanwhile changes the version too: the old YAML, which
	// lacks its name, is refused.
	set, err := e.client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "TOKEN", Value: "v",
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, set.GetSecrets(), []string{"TOKEN"})
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: edited, Version: applied.GetVersion()})
	assertChanged(t, err, "machine", "work")
	now, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, now.GetVersion(), set.GetVersion(), "SetSecret returns the new version")

	deleted, err := e.client.DeleteSecret(ctx, &cagov1.DeleteSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "TOKEN",
	})
	assert.NilError(t, err)
	assert.Equal(t, len(deleted.GetSecrets()), 0)
	assert.Assert(t, deleted.GetVersion() != set.GetVersion())

	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: edited})
	assert.NilError(t, err, "without a version, as before")
}

func TestApplyIdentityConfig_ChecksTheVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	got, err := e.client.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: "team"})
	assert.NilError(t, err)
	const doc = "apiVersion: cago/v1\nkind: Identity\nname: team\ngit:\n  userName: me\n"

	applied, err := e.client.ApplyIdentityConfig(ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: doc, Version: got.GetVersion()})
	assert.NilError(t, err)
	assert.Assert(t, applied.GetVersion() != got.GetVersion())
	_, err = e.client.ApplyIdentityConfig(ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: doc, Version: got.GetVersion()})
	assertChanged(t, err, "identity", "team")
}

func TestApplySettings_ChecksTheVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	got, err := e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	const doc = "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://mirror.example/cago/\n"

	applied, err := e.client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: doc, Version: got.GetVersion()})
	assert.NilError(t, err)
	assert.Assert(t, applied.GetVersion() != got.GetVersion())
	_, err = e.client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: doc, Version: got.GetVersion()})
	assertChanged(t, err, "settings", "")
}
