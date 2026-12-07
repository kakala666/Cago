// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

// detailRig is a cagod with Machine work, configured with every part the
// details show, and identity personal, which adds a Mount.
type detailRig struct {
	d          *cagodtest.Cagod
	code, data string // the Mounts' host directories
	keys       string // the identity's
}

func newDetailRig(t *testing.T) detailRig {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{})
	ctx := t.Context()
	dir := t.TempDir()
	r := detailRig{d: d, code: filepath.Join(dir, "code"), data: filepath.Join(dir, "data"), keys: filepath.Join(dir, "keys")}
	_, err := d.Client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "personal"})
	assert.NilError(t, err)
	_, err = d.Client.ApplyIdentityConfig(ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: fmt.Sprintf(`apiVersion: cago/v1
kind: Identity
name: personal
mounts:
  - host: %q
    target: /home/cago/.keys
`, r.keys)})
	assert.NilError(t, err)
	_, err = d.Client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = d.Client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: fmt.Sprintf(`apiVersion: cago/v1
kind: Machine
name: work
displayName: Client project
identity: personal
resources:
  cpus: 4
  memory: 8GiB
  disk: 100GiB
image: minimal
egress:
  mode: proxy
  proxy: http://alice@proxy.example:3128
hostAccess: [11434, 5432]
portForwards:
  - guest: 3000
  - guest: 5432
    host: 15432
    lan: true
defaultTools: false
tools:
  - claude-code
  - node: 22
mounts:
  - host: %q
    target: /work/app
    writable: true
    sync: true
  - host: %q
    target: /data
`, r.code, r.data)})
	assert.NilError(t, err)
	return r
}

func TestMachineDetail_Stopped(t *testing.T) {
	t.Parallel()
	r := newDetailRig(t)

	got, err := ui.NewMachineService(connect(t, r.d, i18n.English), &picker{}).Detail(t.Context(), "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.MachineDetail{
		Name:         "work",
		Display:      "Client project",
		Identity:     "personal",
		Resources:    ui.Resources{CPUs: 4, Memory: "8GiB", Disk: "100GiB"},
		Image:        ui.ImageMinimal,
		Egress:       ui.Egress{Mode: ui.EgressProxy, Proxy: "http://alice@proxy.example:3128"},
		HostAccess:   []int{5432, 11434},
		DefaultTools: false,
		Tools:        []ui.ToolChoice{{Name: "claude-code"}, {Name: "node", Version: "22"}},
		// As at start, following the host's language, Chinese.
		InstalledTools: []ui.InstalledTool{
			{Name: "node", Version: "22", Source: ui.ToolSelected, Sources: []ui.ToolSource{ui.ToolSelected, ui.ToolDependency}},
			{Name: "claude-code", Source: ui.ToolSelected, Sources: []ui.ToolSource{ui.ToolSelected}},
			{Name: "cjk-fonts", Source: ui.ToolLocale, Sources: []ui.ToolSource{ui.ToolLocale}},
		},
		// A stopped Machine forwards nothing: its rules show, not listening.
		Ports: []ui.PortForward{
			{Protocol: "tcp", GuestPort: 3000, Rule: true},
			{Protocol: "tcp", GuestPort: 5432, Rule: true, LAN: true},
		},
		// The identity's Mounts and the Machine's, by target.
		Mounts: []ui.Mount{
			{Host: r.data, Target: "/data"},
			{Host: r.keys, Target: "/home/cago/.keys", FromIdentity: true},
			{Host: r.code, Target: "/work/app", Writable: true, Sync: true},
		},
	})
}

func TestMachineDetail_Running(t *testing.T) {
	t.Parallel()
	r := newDetailRig(t)
	ctx := t.Context()
	_, err := r.d.Client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	r.d.Runtime.SetPorts(work, []app.PortStatus{
		// Its rule's port was taken: it moved.
		{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:3001"},
		{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "0.0.0.0:15432"},
		// Forwarded on its own, as the Machine listens.
		{Protocol: "tcp", Guest: "127.0.0.1:8080", Host: "127.0.0.1:8080"},
		{Protocol: "udp", Guest: "0.0.0.0:9000", Host: "127.0.0.1:9000", Error: "bind: permission denied"},
	})
	r.d.Runtime.SetSync(work, []app.MountSyncStatus{
		{Target: "/work/app", State: "Staging files on beta", Progress: "3/10 files"},
	})

	got, err := ui.NewMachineService(connect(t, r.d, i18n.English), &picker{}).Detail(ctx, "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Ports, []ui.PortForward{
		{Protocol: "tcp", GuestPort: 3000, Host: "127.0.0.1:3001", Rule: true, MovedFrom: 3000},
		{Protocol: "tcp", GuestPort: 5432, Host: "0.0.0.0:15432", Rule: true, LAN: true},
		{Protocol: "tcp", GuestPort: 8080, Host: "127.0.0.1:8080"},
		{Protocol: "udp", GuestPort: 9000, Failure: "Error: bind: permission denied"},
	})
	assert.DeepEqual(t, got.Mounts[2], ui.Mount{
		Host: r.code, Target: "/work/app", Writable: true, Sync: true,
		SyncStatus: &ui.MountSync{Target: "/work/app", Phase: ui.SyncSyncing, Done: 3, Total: 10},
	})
	assert.Assert(t, got.Mounts[0].SyncStatus == nil, "a shared Mount has no sync")
}

// Tools that cannot be worked out leave the rest of the details.
func TestMachineDetail_ToolsThatCannotBeResolved(t *testing.T) {
	t.Parallel()
	r := newDetailRig(t)
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	deno, err := domain.ParseToolName("deno")
	assert.NilError(t, err)
	m, err := r.d.Store.LoadMachine(work)
	assert.NilError(t, err)
	m.Tools = []domain.ToolSelection{{Name: deno}}
	_, err = r.d.Store.SaveMachine(m, nil)
	assert.NilError(t, err)

	got, err := ui.NewMachineService(connect(t, r.d, i18n.English), &picker{}).Detail(t.Context(), "work")
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Tools, []ui.ToolChoice{{Name: "deno"}})
	assert.Equal(t, len(got.InstalledTools), 0)
	assert.Assert(t, got.ToolsError != nil)
	assert.Equal(t, got.ToolsError.Code, "unknown-tool")
	assert.Assert(t, got.ToolsError.Message != "")
}

func TestMachineDetail_NotFound(t *testing.T) {
	t.Parallel()
	d := cagodtest.New(t, cagodtest.Options{})
	_, err := ui.NewMachineService(connect(t, d, i18n.English), &picker{}).Detail(t.Context(), "nope")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "%v", err)
	assert.DeepEqual(t, *uiErr, ui.ServiceError{Code: "not-found", Message: "Machine nope does not exist."})
}
