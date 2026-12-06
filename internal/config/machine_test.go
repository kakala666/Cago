// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

func TestParseMachine_MinimalFileGetsDefaults(t *testing.T) {
	t.Parallel()
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\n"))
	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, m.Resources, domain.DefaultResources())
	assert.Equal(t, m.Egress.Mode(), domain.EgressDirect)
	assert.Assert(t, m.Identity == nil)
	assert.Assert(t, m.Locale.Language.FollowsHost())
}

func TestParseMachine_FullFile(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/machine-full.yaml")
	assert.NilError(t, err)

	m, err := config.ParseMachine(data)

	assert.NilError(t, err)
	assert.Equal(t, m.Name.String(), "work")
	assert.Equal(t, m.DisplayName, "工作环境")
	assert.Equal(t, m.Identity.String(), "work")
	assert.Equal(t, m.Resources.CPUs, 8)
	assert.Equal(t, m.Resources.Memory.String(), "16GiB")
	assert.Equal(t, m.Resources.Disk.String(), "200GiB")
	assert.Equal(t, m.Egress.Mode(), domain.EgressProxy)
	proxy, _ := m.Egress.Proxy()
	assert.Equal(t, proxy.String(), "socks5://alice@127.0.0.1:7890")
	assert.Equal(t, len(m.HostAccess.Ports()), 2)
	assert.Equal(t, len(m.PortForwards), 2)
	assert.Equal(t, m.PortForwards[0].Host.Number(), uint16(3000))
	assert.Equal(t, m.PortForwards[1].Host.Number(), uint16(15432))
	assert.Assert(t, m.PortForwards[1].LAN)
	assert.Equal(t, m.Locale.Language.String(), "zh_CN.UTF-8")
	assert.Equal(t, m.Locale.Timezone.String(), "Asia/Shanghai")
	assert.Equal(t, len(m.Agents), 2)
	assert.Assert(t, !m.Agents[0].AutoUpdate)
	assert.Assert(t, m.Agents[1].AutoUpdate)
	assert.DeepEqual(t, m.Layer.Env, map[string]string{"GIT_EDITOR": "nano"})
	assert.DeepEqual(t, m.Layer.Secrets, []string{"GH_TOKEN"})
	assert.Equal(t, len(m.Layer.Mounts), 2)
	assert.Equal(t, m.Layer.Mounts[0].Host.String(), `D:\code\app`)
	assert.Assert(t, m.Layer.Mounts[0].Writable)
	assert.Assert(t, !m.Layer.Mounts[1].Writable, "mounts are read-only unless writable")
	assert.Equal(t, m.Workspace.String(), "/work/app")
	assert.DeepEqual(t, m.Layer.ProvisionScripts, []domain.Script{{Content: "apt-get install -y ripgrep\n", AsRoot: true}})
	assert.DeepEqual(t, m.Layer.StartupScripts, []domain.Script{{Content: "echo started"}})
	assert.Assert(t, m.AutoStart)
	assert.Equal(t, m.IdleStop, 30*time.Minute)
}

func TestParseMachine_RejectsWrongHeader(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"missing apiVersion": "kind: Machine\nname: work\n",
		"future apiVersion":  "apiVersion: cago/v2\nkind: Machine\nname: work\n",
		"wrong kind":         "apiVersion: cago/v1\nkind: Identity\nname: work\n",
	} {
		_, err := config.ParseMachine([]byte(doc))
		var headerErr *config.HeaderError
		assert.Assert(t, errors.As(err, &headerErr), "%s: got %v", name, err)
	}
}

func TestParseMachine_RejectsUnknownFieldsWithTheirLine(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: work\ncpu: 4\n"))
	assert.ErrorContains(t, err, "cpu")
	assert.ErrorContains(t, err, "4:")
}

func TestParseMachine_ReportsTheFieldOfAnInvalidValue(t *testing.T) {
	t.Parallel()
	tests := []struct {
		field string
		doc   string
	}{
		{"name", "name: ls\n"},
		{"resources.memory", "name: w\nresources: {memory: 4GB}\n"},
		{"egress.mode", "name: w\negress: {mode: vpn}\n"},
		{"egress.proxy", "name: w\negress: {mode: proxy, proxy: 'socks5://127.0.0.1'}\n"},
		{"egress.proxy", "name: w\negress: {mode: proxy}\n"},
		{"egress.proxy", "name: w\negress: {mode: direct, proxy: 'socks5://127.0.0.1:1080'}\n"},
		{"portForwards[1].guest", "name: w\nportForwards: [{guest: 3000}, {guest: 0}]\n"},
		{"mounts[0].host", "name: w\nmounts: [{host: 'relative', target: /x}]\n"},
		{"mounts[0].target", "name: w\nmounts: [{host: 'D:/x', target: relative}]\n"},
		{"env.MY-VAR", "name: w\nenv: {MY-VAR: x}\n"},
		{"locale.timezone", "name: w\nlocale: {timezone: 'Asia/Shang hai'}\n"},
		{"agents[0].name", "name: w\nagents: [{name: Codex}]\n"},
		{"idleStop", "name: w\nidleStop: soon\n"},
	}
	for _, tt := range tests {
		t.Run(tt.field+" "+tt.doc, func(t *testing.T) {
			t.Parallel()
			_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\n" + tt.doc))
			var fieldErr *config.FieldError
			assert.Assert(t, errors.As(err, &fieldErr), "got %v", err)
			assert.Equal(t, fieldErr.Field, tt.field)
		})
	}
}

func TestParseMachine_RejectsAProxyPasswordInTheFile(t *testing.T) {
	t.Parallel()
	const password = "s3cret-Pa55"
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\n" +
		"egress: {mode: proxy, proxy: 'socks5://alice:" + password + "@127.0.0.1:1080'}\n"))
	var fieldErr *config.FieldError
	assert.Assert(t, errors.As(err, &fieldErr))
	assert.Equal(t, fieldErr.Field, "egress.proxy")
	assert.Assert(t, !strings.Contains(err.Error(), password), "error leaked the password: %v", err)
}

func TestParseMachine_WorkspaceSyncIsOnUnlessTurnedOff(t *testing.T) {
	t.Parallel()
	m, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\n"))
	assert.NilError(t, err)
	assert.Assert(t, m.WorkspaceSync)

	m, err = config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nworkspaceSync: false\n"))
	assert.NilError(t, err)
	assert.Assert(t, !m.WorkspaceSync)

	out, err := config.FormatMachine(m)
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(string(out), "workspaceSync: false"), "%s", out)
}

func TestParseMachine_ValidatesTheWholeMachine(t *testing.T) {
	t.Parallel()
	_, err := config.ParseMachine([]byte("apiVersion: cago/v1\nkind: Machine\nname: w\nworkspace: /nowhere\n"))
	var wsErr *domain.WorkspaceError
	assert.Assert(t, errors.As(err, &wsErr), "got %v", err)
}
