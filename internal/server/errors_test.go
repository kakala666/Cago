// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/i18n/reason"
)

const (
	machineHead  = "apiVersion: cago/v1\nkind: Machine\nname: work\n"
	identityHead = "apiVersion: cago/v1\nkind: Identity\nname: solo\n"
)

// teamIdentity is bound by the Machines below that need an Identity.
const teamIdentity = `apiVersion: cago/v1
kind: Identity
name: team
mounts:
  - host: D:/team/claude
    target: ~/.claude
  - host: D:/team/codex
    target: ~/.codex
    sync: true
`

type errorCase struct {
	name     string
	yaml     string
	code     codes.Code
	reason   string
	metadata map[string]string
	// partial: metadata holds at least these entries, not only them.
	partial bool
}

// machineErrors are machine.yaml documents cagod refuses, and how.
var machineErrors = []errorCase{
	{
		name: "machine name", yaml: strings.Replace(machineHead, "name: work", "name: 9work", 1),
		reason: "machine-name/must-start-with-letter", metadata: map[string]string{"field": "name", "input": "9work"},
	},
	{
		name: "reserved machine name", yaml: strings.Replace(machineHead, "name: work", "name: ls", 1),
		reason: "machine-name/reserved", metadata: map[string]string{"field": "name", "input": "ls"},
	},
	{
		name: "identity name", yaml: machineHead + "identity: team-\n",
		reason: "identity-name/ends-with-hyphen", metadata: map[string]string{"field": "identity", "input": "team-"},
	},
	{
		name: "unknown identity", yaml: machineHead + "identity: ghost\n",
		code: codes.NotFound, reason: "not-found", metadata: map[string]string{"field": "identity", "identity": "ghost"},
	},
	{
		name: "display name", yaml: machineHead + "displayName: \"Work\\u2028Two\"\n",
		reason: "control-char", metadata: map[string]string{"field": "displayName"},
	},
	{
		name: "env name", yaml: machineHead + "env:\n  1TOKEN: x\n",
		reason: "env-name", metadata: map[string]string{"field": "env.1TOKEN", "name": "1TOKEN"},
	},
	{
		name: "secret name", yaml: machineHead + "secrets:\n  - OK\n  - BAD-NAME\n",
		reason: "env-name", metadata: map[string]string{"field": "secrets[1]", "name": "BAD-NAME"},
	},
	{
		name: "env and secret", yaml: machineHead + "env:\n  TOKEN: x\nsecrets:\n  - OTHER\n  - TOKEN\n",
		reason: "env-conflict", metadata: map[string]string{"field": "secrets[1]", "name": "TOKEN", "layer": "machine"},
	},
	{
		name: "egress mode", yaml: machineHead + "egress:\n  mode: vpn\n",
		reason: "egress/unknown-mode", metadata: map[string]string{"field": "egress.mode", "mode": "vpn"},
	},
	{
		name: "proxy without its mode", yaml: machineHead + "egress:\n  mode: direct\n  proxy: http://proxy:8080\n",
		reason: "egress/proxy-not-allowed", metadata: map[string]string{"field": "egress.proxy", "mode": "direct"},
	},
	{
		name: "proxy mode without a proxy", yaml: machineHead + "egress:\n  mode: proxy\n",
		reason: "egress/proxy-required", metadata: map[string]string{"field": "egress.proxy"},
	},
	{
		name: "proxy", yaml: machineHead + "egress:\n  mode: proxy\n  proxy: ftp://proxy:21\n",
		reason: "proxy/unsupported-scheme", metadata: map[string]string{"field": "egress.proxy"},
	},
	{
		name: "proxy password", yaml: machineHead + "egress:\n  mode: proxy\n  proxy: http://me:hunter2@proxy:8080\n",
		reason: "proxy/password-in-file", metadata: map[string]string{"field": "egress.proxy"},
	},
	{
		name: "host path", yaml: machineHead + "mounts:\n  - host: code/app\n    target: /work\n",
		reason: "host-path/not-absolute", metadata: map[string]string{"field": "mounts[0].host", "input": "code/app"},
	},
	{
		name: "no host path", yaml: machineHead + "mounts:\n  - host: \"\"\n    target: /work\n",
		reason: "host-path/empty", metadata: map[string]string{"field": "mounts[0].host"}, partial: true,
	},
	{
		name: "guest path", yaml: machineHead + "mounts:\n  - host: D:/code\n    target: work\n",
		reason: "guest-path/not-absolute", metadata: map[string]string{"field": "mounts[0].target", "input": "work"},
	},
	{
		name: "workdir", yaml: machineHead + "workdir: \"~alice\"\n",
		reason: "guest-path/unsupported-tilde", metadata: map[string]string{"field": "workdir", "input": "~alice"},
	},
	{
		name:   "duplicate mount",
		yaml:   machineHead + "mounts:\n  - host: D:/a\n    target: /work\n  - host: D:/b\n    target: /work/\n",
		reason: "mount/duplicate",
		metadata: map[string]string{
			"field": "mounts[1]", "target": "/work", "other": "/work", "other-field": "mounts[0]", "other-layer": "machine",
		},
	},
	{
		name:   "overlapping mounts",
		yaml:   machineHead + "mounts:\n  - host: D:/a\n    target: /work\n  - host: D:/b\n    target: /work/b\n",
		reason: "mount/overlapping",
		metadata: map[string]string{
			"field": "mounts[1]", "target": "/work/b", "other": "/work", "other-field": "mounts[0]", "other-layer": "machine",
		},
	},
	{
		name:   "a mount inside the identity's",
		yaml:   machineHead + "identity: team\nmounts:\n  - host: D:/me/skills\n    target: ~/.claude/skills\n",
		reason: "mount/overlapping",
		metadata: map[string]string{
			"field": "mounts[0]", "target": "/home/cago/.claude/skills", "other": "/home/cago/.claude",
			"other-layer": "identity", "identity": "team",
		},
	},
	{
		name:   "a mount around the identity's",
		yaml:   machineHead + "identity: team\nmounts:\n  - host: D:/me\n    target: /home/cago\n",
		reason: "mount/overlapping",
		metadata: map[string]string{
			"field": "mounts[0]", "target": "/home/cago", "other": "/home/cago/.claude",
			"other-layer": "identity", "identity": "team",
		},
	},
	{
		name: "synced home", yaml: machineHead + "mounts:\n  - host: D:/me\n    target: \"~\"\n    sync: true\n",
		reason: "sync-mount", metadata: map[string]string{"field": "mounts[0]", "target": "/home/cago", "layer": "machine"},
	},
	{
		name: "language", yaml: machineHead + "locale:\n  language: chinese\n",
		reason: "locale/language", metadata: map[string]string{"field": "locale.language", "input": "chinese"},
	},
	{
		name: "timezone", yaml: machineHead + "locale:\n  timezone: Asia//Shanghai\n",
		reason: "locale/timezone", metadata: map[string]string{"field": "locale.timezone", "input": "Asia//Shanghai"},
	},
	{
		name: "size", yaml: machineHead + "resources:\n  memory: 4GB\n",
		reason: "size", metadata: map[string]string{"field": "resources.memory", "input": "4GB"},
	},
	{
		name: "cpus", yaml: machineHead + "resources:\n  cpus: -1\n",
		reason: "resources/cpus", metadata: map[string]string{"field": "resources.cpus", "minimum": "1"},
	},
	{
		name: "memory", yaml: machineHead + "resources:\n  memory: 512MiB\n",
		reason: "resources/memory", metadata: map[string]string{"field": "resources.memory", "minimum": "1GiB"},
	},
	{
		name: "disk", yaml: machineHead + "resources:\n  disk: 5GiB\n",
		reason: "resources/disk", metadata: map[string]string{"field": "resources.disk", "minimum": "10GiB"},
	},
	{
		name: "host access", yaml: machineHead + "hostAccess: [5432, 70000]\n",
		reason: "port", metadata: map[string]string{"field": "hostAccess[1]", "input": "70000"},
	},
	{
		name: "port", yaml: machineHead + "portForwards:\n  - guest: 0\n",
		reason: "port", metadata: map[string]string{"field": "portForwards[0].guest", "input": "0"},
	},
	{
		name: "host port", yaml: machineHead + "portForwards:\n  - guest: 3000\n    host: 70000\n",
		reason: "port", metadata: map[string]string{"field": "portForwards[0].host", "input": "70000"},
	},
	{
		name:     "port forward conflict",
		yaml:     machineHead + "portForwards:\n  - guest: 3000\n    host: 8080\n  - guest: 8080\n",
		reason:   "port-forward-conflict",
		metadata: map[string]string{"field": "portForwards[1]", "port": "8080", "other-field": "portForwards[0]"},
	},
	{
		name: "image", yaml: machineHead + "image: fancy\n",
		reason: "image", metadata: map[string]string{"field": "image", "input": "fancy"},
	},
	{
		name: "tool name", yaml: machineHead + "tools:\n  - Bun\n",
		reason: "tool-name", metadata: map[string]string{"field": "tools[0]", "input": "Bun"},
	},
	{
		name: "tool entry", yaml: machineHead + "tools:\n  - bun\n  - [node]\n",
		reason: "tool-entry", metadata: map[string]string{"field": "tools[1]"},
	},
	{
		name: "tool setting", yaml: machineHead + "tools:\n  - codex: {update: yes please}\n",
		reason: "tool-entry", metadata: map[string]string{"field": "tools[0]"},
	},
	{
		name: "tool twice", yaml: machineHead + "tools:\n  - bun\n  - jq\n  - bun\n",
		reason: "tool-duplicate", metadata: map[string]string{"field": "tools[2]", "tool": "bun"},
	},
	{
		name: "unknown tool", yaml: machineHead + "tools:\n  - bun\n  - nope\n",
		reason: "unknown-tool", metadata: map[string]string{"field": "tools[1]", "tool": "nope"},
	},
	{
		name: "tool version", yaml: machineHead + "tools:\n  - node: \"99\"\n",
		reason: "tool-version", metadata: map[string]string{"field": "tools[0]", "tool": "node", "version": "99"}, partial: true,
	},
	{
		name: "tool update", yaml: machineHead + "tools:\n  - bun: {update: true}\n",
		reason: "tool-update", metadata: map[string]string{"field": "tools[0]", "tool": "bun"},
	},
	{
		name: "idle stop", yaml: machineHead + "idleStop: soon\n",
		reason: "idle-stop", metadata: map[string]string{"field": "idleStop", "input": "soon"},
	},
	{name: "syntax", yaml: machineHead + "cpu: 4\n", reason: "config-syntax"},
	{
		name: "header", yaml: "apiVersion: cago/v2\nkind: Machine\nname: work\n",
		reason: "config-header", metadata: map[string]string{"apiVersion": "cago/v2", "kind": "Machine", "want-kind": "Machine"},
	},
}

// identityErrors are identity.yaml documents cagod refuses, and how.
var identityErrors = []errorCase{
	{
		name: "identity name", yaml: strings.Replace(identityHead, "name: solo", "name: \"\"", 1),
		reason: "identity-name/empty", metadata: map[string]string{"field": "name", "input": ""},
	},
	{
		name: "description", yaml: identityHead + "description: \"line one\\nline two\"\n",
		reason: "control-char", metadata: map[string]string{"field": "description"},
	},
	{
		name: "zero-width description", yaml: identityHead + "description: \"Work\\u200b\"\n",
		reason: "control-char", metadata: map[string]string{"field": "description"},
	},
	{
		name: "ssh", yaml: identityHead + "ssh:\n  keys: [D:/keys/id]\n  hostAgent: true\n",
		reason: "ssh-exclusive", metadata: map[string]string{"field": "ssh"},
	},
	{
		name: "ssh key", yaml: identityHead + "ssh:\n  keys: [D:/keys/id, id_rsa]\n",
		reason: "host-path/not-absolute", metadata: map[string]string{"field": "ssh.keys[1]", "input": "id_rsa"},
	},
	{
		name: "env and secret", yaml: identityHead + "env:\n  TOKEN: x\nsecrets:\n  - TOKEN\n",
		reason: "env-conflict", metadata: map[string]string{"field": "secrets[0]", "name": "TOKEN", "layer": "identity"},
	},
	{
		name:   "duplicate mount",
		yaml:   identityHead + "mounts:\n  - host: D:/a\n    target: /work\n  - host: D:/b\n    target: /work\n",
		reason: "mount/duplicate",
		metadata: map[string]string{
			"field": "mounts[1]", "target": "/work", "other": "/work", "other-field": "mounts[0]", "other-layer": "identity",
		},
	},
	{
		name: "synced home", yaml: identityHead + "mounts:\n  - host: D:/me\n    target: /home\n    sync: true\n",
		reason: "sync-mount", metadata: map[string]string{"field": "mounts[0]", "target": "/home", "layer": "identity"},
	},
}

func checkError(t *testing.T, tc errorCase, err error) {
	t.Helper()
	code, info := errorInfo(t, err)
	assert.Equal(t, code, cmpCode(tc.code), "%v", err)
	assert.Equal(t, info.GetReason(), tc.reason, "%v", err)
	if tc.partial {
		for k, v := range tc.metadata {
			assert.Equal(t, info.GetMetadata()[k], v, "%s in %v", k, info.GetMetadata())
		}
	} else {
		want := tc.metadata
		if want == nil {
			want = map[string]string{}
		}
		got := info.GetMetadata()
		if got == nil {
			got = map[string]string{}
		}
		assert.DeepEqual(t, got, want)
	}
	// Every reason cagod gives has a message of its own in both languages.
	for _, lang := range []i18n.Lang{i18n.English, i18n.Chinese} {
		p := i18n.New(lang)
		assert.Assert(t, reason.Known(tc.reason), "%s has no message", tc.reason)
		msg := reason.Describe(p, err, "")
		assert.Assert(t, !strings.HasPrefix(msg, p.T("error.invalid-config", "")), "%s: %s", tc.reason, msg)
	}
}

func cmpCode(c codes.Code) codes.Code {
	if c == codes.OK {
		return codes.InvalidArgument
	}
	return c
}

func TestErrors_MachineConfiguration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: teamIdentity})
	assert.NilError(t, err)
	for _, tc := range machineErrors {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Yaml: tc.yaml})
			checkError(t, tc, err)
		})
	}
}

func TestErrors_IdentityConfiguration(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	for _, tc := range identityErrors {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: tc.yaml})
			checkError(t, tc, err)
		})
	}
}

func TestErrors_Names(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: strings.Repeat("a", 33)})
	checkError(t, errorCase{reason: "machine-name/too-long", metadata: map[string]string{"input": strings.Repeat("a", 33)}}, err)
	_, err = e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "a_b"})
	checkError(t, errorCase{reason: "identity-name/invalid-char", metadata: map[string]string{"input": "a_b"}}, err)
	_, err = e.client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "-1"})
	checkError(t, errorCase{reason: "snapshot-name/must-start-with-letter", metadata: map[string]string{"input": "-1"}}, err)
	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "other", Template: "No_Such"})
	checkError(t, errorCase{reason: "template-name", metadata: map[string]string{"input": "No_Such"}}, err)
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "A-B", Value: "x",
	})
	checkError(t, errorCase{reason: "env-name", metadata: map[string]string{"name": "A-B"}}, err)
}

// What does not exist is named with its kind, so that clients say what it
// is: a Snapshot's name is no Machine's.
func TestErrors_NotFoundNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)

	notFound := func(kind, name string) errorCase {
		return errorCase{code: codes.NotFound, reason: "not-found", metadata: map[string]string{"kind": kind, "name": name}}
	}
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "nope"})
	checkError(t, notFound("machine", "nope"), err)
	assert.Equal(t, reason.Describe(i18n.New(i18n.Chinese), err, "nope"), "机器 nope 不存在。")
	assert.Equal(t, reason.Describe(i18n.New(i18n.English), err, "nope"), "Machine nope does not exist.")

	_, err = e.client.RestoreSnapshot(ctx, &cagov1.RestoreSnapshotRequest{Machine: "work", Snapshot: "base"})
	checkError(t, notFound("snapshot", "base"), err)
	assert.Equal(t, reason.Describe(i18n.New(i18n.Chinese), err, "work"), "快照 base 不存在。")
	// A Machine never started has no snapshots at all.
	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "fresh"})
	assert.NilError(t, err)
	_, err = e.client.DeleteSnapshot(ctx, &cagov1.DeleteSnapshotRequest{Machine: "fresh", Snapshot: "base"})
	checkError(t, notFound("snapshot", "base"), err)
	assert.Equal(t, reason.Describe(i18n.New(i18n.Chinese), err, "fresh"), "快照 base 不存在。")

	_, err = e.client.DeleteIdentity(ctx, &cagov1.DeleteIdentityRequest{Name: "ghost"})
	checkError(t, notFound("identity", "ghost"), err)
	_, err = e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "ghost"})
	checkError(t, notFound("template", "ghost"), err)
	_, err = e.client.DeleteSecret(ctx, &cagov1.DeleteSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}}, Name: "TOKEN",
	})
	checkError(t, notFound("secret", "TOKEN"), err)
	assert.Equal(t, reason.Describe(i18n.New(i18n.English), err, "work"), "Secret TOKEN does not exist.")
}

// A snapshot name that several of a Machine's snapshots share (QEMU allows
// it, Cago never takes one so) is refused with a reason clients describe.
func TestErrors_SnapshotNameShared(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	twice, err := domain.ParseSnapshotName("twice")
	assert.NilError(t, err)
	e.runtime.FailSnapshots(&domain.SnapshotNameSharedError{Machine: work, Snapshot: twice, IDs: []string{"1", "3"}})

	_, err = e.client.DeleteSnapshot(ctx, &cagov1.DeleteSnapshotRequest{Machine: "work", Snapshot: "twice"})

	checkError(t, errorCase{code: codes.FailedPrecondition, reason: "snapshot-name-shared", metadata: map[string]string{
		"machine": "work", "snapshot": "twice", "count": "2", "ids": "1, 3",
	}}, err)
	assert.Equal(t, reason.Describe(i18n.New(i18n.Chinese), err, "work"),
		"机器 work 有 2 个名为 twice 的快照（QEMU ID 为 1, 3），无法确定要操作哪一个。请用 qemu-img snapshot -d 删掉多余的，只留一个。")
}

func TestErrors_ResourcesChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Yaml: machineHead + "resources:\n  disk: 50GiB\n"})
	assert.NilError(t, err)

	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: machineHead + "resources:\n  disk: 20GiB\n"})

	checkError(t, errorCase{reason: "resources/disk-shrink", metadata: map[string]string{
		"field": "resources.disk", "from": "50GiB", "to": "20GiB",
	}}, err)
}

// A start that fails reports why in its machine_state event too, with the
// reason and metadata its RPC's error has, so a client that did not start it
// can describe it.
func TestErrors_AFailedStartsEventCarriesTheReason(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	stream := watch(t, e, "work")
	e.runtime.FailStart(&app.ReadOnlyMountError{Machine: "work", Target: "/work/docs"})

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.ErrorContains(t, err, "read-only")

	var failed *cagov1.MachineStateChanged
	for failed == nil {
		ev, err := stream.Recv()
		assert.NilError(t, err)
		if st := ev.GetMachineState(); st.GetError() != "" {
			failed = st
		}
	}
	assert.Equal(t, failed.GetReason(), "read-only-mount")
	assert.DeepEqual(t, failed.GetMetadata(), map[string]string{"machine": "work", "target": "/work/docs"})
}

// A Machine whose Mounts clash with its Identity's, edited by hand, fails to
// start with where the clash is.
func TestErrors_AStartRefusedForMountsNamesThem(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Yaml: teamIdentity})
	assert.NilError(t, err)
	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	m, err := e.store.LoadMachine(mustMachineName(t, "work"))
	assert.NilError(t, err)
	id := mustIdentityName(t, "team")
	m.Identity = &id
	target, err := domain.ParseGuestPath("~/.codex/sessions")
	assert.NilError(t, err)
	host, err := domain.ParseHostPath("D:/elsewhere")
	assert.NilError(t, err)
	m.Layer.Mounts = []domain.Mount{{Host: host, Target: target}}
	_, err = e.store.SaveMachine(m, nil)
	assert.NilError(t, err)

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})

	checkError(t, errorCase{reason: "mount/overlapping", metadata: map[string]string{
		"field": "mounts[0]", "target": "/home/cago/.codex/sessions", "other": "/home/cago/.codex",
		"other-layer": "identity", "identity": "team",
	}}, err)
}

func mustMachineName(t *testing.T, s string) domain.MachineName {
	t.Helper()
	n, err := domain.ParseMachineName(s)
	assert.NilError(t, err)
	return n
}

func mustIdentityName(t *testing.T, s string) domain.IdentityName {
	t.Helper()
	n, err := domain.ParseIdentityName(s)
	assert.NilError(t, err)
	return n
}
