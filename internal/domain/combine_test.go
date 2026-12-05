// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain_test

import (
	"errors"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/domain"
)

func TestCombine_EnvMachineOverridesIdentity(t *testing.T) {
	t.Parallel()
	identity := &domain.Layer{Env: map[string]string{
		"ANTHROPIC_API_KEY": "from-identity",
		"GIT_EDITOR":        "vim",
	}}
	machine := domain.Layer{Env: map[string]string{
		"GIT_EDITOR": "nano",
		"PATH_EXTRA": "/opt/tools/bin",
	}}

	got, err := domain.Combine(identity, machine)

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Env, map[string]string{
		"ANTHROPIC_API_KEY": "from-identity",
		"GIT_EDITOR":        "nano",
		"PATH_EXTRA":        "/opt/tools/bin",
	})
}

func TestCombine_WithoutIdentityUsesMachineEnv(t *testing.T) {
	t.Parallel()
	machine := domain.Layer{Env: map[string]string{"PATH_EXTRA": "/opt/tools/bin"}}

	got, err := domain.Combine(nil, machine)

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Env, map[string]string{"PATH_EXTRA": "/opt/tools/bin"})
}

func TestCombine_ScriptsRunIdentityFirstThenMachine(t *testing.T) {
	t.Parallel()
	identity := &domain.Layer{
		ProvisionScripts: []domain.Script{{Content: "id-provision-1"}, {Content: "id-provision-2", AsRoot: true}},
		StartupScripts:   []domain.Script{{Content: "id-startup"}},
	}
	machine := domain.Layer{
		ProvisionScripts: []domain.Script{{Content: "m-provision", AsRoot: true}},
		StartupScripts:   []domain.Script{{Content: "m-startup-1"}, {Content: "m-startup-2"}},
	}

	got, err := domain.Combine(identity, machine)

	assert.NilError(t, err)
	assert.DeepEqual(t, got.ProvisionScripts, []domain.Script{
		{Content: "id-provision-1"},
		{Content: "id-provision-2", AsRoot: true},
		{Content: "m-provision", AsRoot: true},
	})
	assert.DeepEqual(t, got.StartupScripts, []domain.Script{
		{Content: "id-startup"},
		{Content: "m-startup-1"},
		{Content: "m-startup-2"},
	})
}

// mountView is what a caller can observe about a Mount.
type mountView struct {
	Host     string
	Target   string
	Writable bool
}

func viewMounts(ms []domain.Mount) []mountView {
	views := make([]mountView, 0, len(ms))
	for _, m := range ms {
		views = append(views, mountView{m.Host.String(), m.Target.String(), m.Writable})
	}
	return views
}

func mount(t *testing.T, host, target string, writable bool) domain.Mount {
	t.Helper()
	h, err := domain.ParseHostPath(host)
	assert.NilError(t, err)
	g, err := domain.ParseGuestPath(target)
	assert.NilError(t, err)
	return domain.Mount{Host: h, Target: g, Writable: writable}
}

func TestCombine_MachineMountReplacesIdentityMountWithSameTarget(t *testing.T) {
	t.Parallel()
	identity := &domain.Layer{Mounts: []domain.Mount{
		mount(t, `D:\identities\work\claude`, "~/.claude", true),
		mount(t, `D:\identities\work\codex`, "~/.codex", true),
	}}
	machine := domain.Layer{Mounts: []domain.Mount{
		mount(t, `E:\code\app`, "/work/app", true),
		mount(t, `C:\Users\me\.claude`, "/home/cago/.claude/", false),
	}}

	got, err := domain.Combine(identity, machine)

	assert.NilError(t, err)
	assert.DeepEqual(t, viewMounts(got.Mounts), []mountView{
		{`C:\Users\me\.claude`, "/home/cago/.claude", false},
		{`D:\identities\work\codex`, "/home/cago/.codex", true},
		{`E:\code\app`, "/work/app", true},
	})
}

func TestCombine_RejectsDuplicateTargetsWithinALayer(t *testing.T) {
	t.Parallel()
	duplicated := []domain.Mount{
		mount(t, `D:\a`, "~/.claude", true),
		mount(t, `D:\b`, "/home/cago/.claude", true),
	}
	tests := []struct {
		name     string
		identity *domain.Layer
		machine  domain.Layer
	}{
		{"within the identity", &domain.Layer{Mounts: duplicated}, domain.Layer{}},
		{"within the machine", nil, domain.Layer{Mounts: duplicated}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.Combine(tt.identity, tt.machine)
			var conflict *domain.MountConflictError
			assert.Assert(t, errors.As(err, &conflict), "expected *MountConflictError, got %v", err)
			assert.Equal(t, conflict.Reason, domain.MountDuplicate)
			assert.Equal(t, conflict.Target.String(), "/home/cago/.claude")
		})
	}
}

func TestCombine_MergesConsistentNestedMountsIntoTheOuterOne(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		identity []domain.Mount
		machine  []domain.Mount
		want     []mountView
	}{
		{
			name:     "child is the matching subdirectory, despite case and separators",
			identity: []domain.Mount{mount(t, `C:\Users\me\.claude`, "~/.claude", true)},
			machine:  []domain.Mount{mount(t, "c:/users/ME/.claude/skills", "~/.claude/skills", true)},
			want:     []mountView{{`C:\Users\me\.claude`, "/home/cago/.claude", true}},
		},
		{
			name: "three levels collapse into the outermost",
			machine: []domain.Mount{
				mount(t, `D:\code\app\src\lib`, "/work/app/src/lib", false),
				mount(t, `D:\code\app`, "/work/app", false),
				mount(t, `D:\code\app\src`, "/work/app/src", false),
			},
			want: []mountView{{`D:\code\app`, "/work/app", false}},
		},
		{
			name: "a shared name prefix is not nesting",
			machine: []domain.Mount{
				mount(t, `D:\a`, "~/.claude", true),
				mount(t, `D:\b`, "~/.claude-old", true),
			},
			want: []mountView{
				{`D:\a`, "/home/cago/.claude", true},
				{`D:\b`, "/home/cago/.claude-old", true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.Combine(&domain.Layer{Mounts: tt.identity}, domain.Layer{Mounts: tt.machine})
			assert.NilError(t, err)
			assert.DeepEqual(t, viewMounts(got.Mounts), tt.want)
		})
	}
}

func TestCombine_RejectsInconsistentNestedMounts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		identity []domain.Mount
		machine  []domain.Mount
	}{
		{
			name:     "different host directory",
			identity: []domain.Mount{mount(t, `D:\identities\work\claude`, "~/.claude", true)},
			machine:  []domain.Mount{mount(t, `E:\team-skills`, "~/.claude/skills", true)},
		},
		{
			name: "read-only inside writable",
			machine: []domain.Mount{
				mount(t, `C:\Users\me\.claude`, "~/.claude", true),
				mount(t, `C:\Users\me\.claude\skills`, "~/.claude/skills", false),
			},
		},
		{
			name: "writable inside read-only",
			machine: []domain.Mount{
				mount(t, `C:\Users\me\.claude`, "~/.claude", false),
				mount(t, `C:\Users\me\.claude\skills`, "~/.claude/skills", true),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.Combine(&domain.Layer{Mounts: tt.identity}, domain.Layer{Mounts: tt.machine})
			var conflict *domain.MountConflictError
			assert.Assert(t, errors.As(err, &conflict), "expected *MountConflictError, got %v", err)
			assert.Equal(t, conflict.Reason, domain.MountOverlapping)
			assert.Equal(t, conflict.Target.String(), "/home/cago/.claude/skills")
			assert.Equal(t, conflict.Other.String(), "/home/cago/.claude")
		})
	}
}

func TestCombine_SecretsRecordWhereTheirValueLives(t *testing.T) {
	t.Parallel()
	identity := &domain.Layer{
		Env:     map[string]string{"GIT_EDITOR": "vim"},
		Secrets: []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY"},
	}
	machine := domain.Layer{
		Env:     map[string]string{"OPENAI_API_KEY": "sk-local-dev"},
		Secrets: []string{"GIT_EDITOR", "GH_TOKEN"},
	}

	got, err := domain.Combine(identity, machine)

	assert.NilError(t, err)
	assert.DeepEqual(t, got.Env, map[string]string{"OPENAI_API_KEY": "sk-local-dev"})
	assert.DeepEqual(t, got.Secrets, map[string]domain.SecretOrigin{
		"ANTHROPIC_API_KEY": domain.FromIdentity,
		"GIT_EDITOR":        domain.FromMachine,
		"GH_TOKEN":          domain.FromMachine,
	})
}

func TestCombine_RejectsANameThatIsBothEnvAndSecretInOneLayer(t *testing.T) {
	t.Parallel()
	layer := domain.Layer{Env: map[string]string{"TOKEN": "x"}, Secrets: []string{"TOKEN"}}
	for name, run := range map[string]func() error{
		"identity": func() error { _, err := domain.Combine(&layer, domain.Layer{}); return err },
		"machine":  func() error { _, err := domain.Combine(nil, layer); return err },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var envErr *domain.EnvConflictError
			assert.Assert(t, errors.As(run(), &envErr))
			assert.Equal(t, envErr.Name, "TOKEN")
		})
	}
}
