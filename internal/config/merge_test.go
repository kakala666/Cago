// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config_test

import (
	"os"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

const header = "apiVersion: cago/v1\nkind: Machine\nname: work\n"

func TestEditMachine_ChangesOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		text   string
		change func(*domain.Machine)
		want   string
	}{
		{
			name:   "a scalar, keeping its comment",
			text:   header + "# sized for the build\nresources:\n  cpus: 2 # two are enough\n  memory: '8GiB'\n",
			change: func(m *domain.Machine) { m.Resources.CPUs = 6 },
			want:   header + "# sized for the build\nresources:\n  cpus: 6 # two are enough\n  memory: '8GiB'\n",
		},
		{
			name:   "nothing: the text as written, byte for byte",
			text:   "# mine\r\napiVersion: \"cago/v1\"\nkind: 'Machine'\nname:   work   # here\nmounts:\n- host: 'E:\\src\\x'\n  target: /w\n",
			change: func(*domain.Machine) {},
			want:   "# mine\r\napiVersion: \"cago/v1\"\nkind: 'Machine'\nname:   work   # here\nmounts:\n- host: 'E:\\src\\x'\n  target: /w\n",
		},
		{
			name:   "a key deleted, with the comment above it",
			text:   header + "autoStart: true\n# stop when idle\nidleStop: 30m # half an hour\nworkdir: /w\n",
			change: func(m *domain.Machine) { m.IdleStop = domain.Never },
			want:   header + "autoStart: true\nworkdir: /w\n",
		},
		{
			name:   "a key added at the end, defaults left out",
			text:   header + "# trailing comment\n",
			change: func(m *domain.Machine) { m.Resources.Memory = must(domain.ParseSize("8GiB")) },
			want:   header + "resources:\n  memory: 8GiB\n# trailing comment\n",
		},
		{
			name:   "a key added to a mapping written in part",
			text:   header + "resources:\n  cpus: 2 # two\nautoStart: true\n",
			change: func(m *domain.Machine) { m.Resources.Disk = must(domain.ParseSize("200GiB")) },
			want:   header + "resources:\n  cpus: 2 # two\n  disk: 200GiB\nautoStart: true\n",
		},
		{
			name: "an entry of a sequence, replaced whole",
			text: header + "mounts:\n  # the code\n  - host: 'E:\\src\\a' # A\n    target: /a\n  - host: \"E:\\\\src\\\\b\"\n    target: /b\n",
			change: func(m *domain.Machine) {
				m.Layer.Mounts[1].Writable = true
			},
			want: header + "mounts:\n  # the code\n  - host: 'E:\\src\\a' # A\n    target: /a\n  - host: E:/src/b\n    target: /b\n    writable: true\n",
		},
		{
			name: "an entry removed from a sequence",
			text: header + "hostAccess:\n  - 8080\n  # the database\n  - 5432\nautoStart: true\n",
			change: func(m *domain.Machine) {
				m.HostAccess = must(domain.NewHostAccess([]int{8080}))
			},
			want: header + "hostAccess:\n  - 8080\nautoStart: true\n",
		},
		{
			name: "an entry added to a sequence",
			text: header + "hostAccess:\n- 8080 # web\nautoStart: true\n",
			change: func(m *domain.Machine) {
				m.HostAccess = must(domain.NewHostAccess([]int{8080, 9090}))
			},
			want: header + "hostAccess:\n- 8080 # web\n- 9090\nautoStart: true\n",
		},
		{
			name: "a flow mapping, staying one",
			text: header + "env: {A: \"1\", B: 'x'} # vars\n",
			change: func(m *domain.Machine) {
				m.Layer.Env["C"] = "y"
			},
			want: header + "env: {A: \"1\", B: x, C: \"y\"} # vars\n",
		},
		{
			name:   "a Windows path kept as written beside a change",
			text:   header + "workdir: /w\nmounts:\n  - host: 'E:\\tmp\\x'\n    target: /x\n",
			change: func(m *domain.Machine) { m.Workdir = must(domain.ParseGuestPath("/x")) },
			want:   header + "workdir: /x\nmounts:\n  - host: 'E:\\tmp\\x'\n    target: /x\n",
		},
		{
			name:   "a block value replaced by a scalar",
			text:   header + "egress:\n  mode: direct # for now\nautoStart: true\n",
			change: func(m *domain.Machine) { m.Egress = domain.OfflineEgress() },
			want:   header + "egress:\n  mode: offline # for now\nautoStart: true\n",
		},
		{
			name:   "a flow sequence, staying one",
			text:   header + "tools: [bun, node: 22]\n",
			change: func(m *domain.Machine) { m.Tools = m.Tools[1:] },
			want:   header + "tools: [{node: \"22\"}]\n",
		},
		{
			name:   "multibyte text before a changed value",
			text:   "apiVersion: cago/v1\nkind: Machine\nname: work\ndisplayName: 工作机 # 名字\nautoStart: false # 不自动启动\n",
			change: func(m *domain.Machine) { m.AutoStart = true },
			want:   "apiVersion: cago/v1\nkind: Machine\nname: work\ndisplayName: 工作机 # 名字\nautoStart: true # 不自动启动\n",
		},
		{
			name:   "Windows line endings, made \\n by a change",
			text:   "apiVersion: cago/v1\r\nkind: Machine\r\nname: work\r\nworkdir: \"/w\" # here\r\n",
			change: func(m *domain.Machine) { m.Workdir = must(domain.ParseGuestPath("/x")) },
			want:   header + "workdir: /x # here\n",
		},
		{
			name:   "a key deleted from a nested mapping",
			text:   header + "locale:\n  language: zh-CN\n  # the office's\n  timezone: Asia/Shanghai\nautoStart: true\n",
			change: func(m *domain.Machine) { m.Locale.Timezone = domain.Timezone{} },
			want:   header + "locale:\n  language: zh-CN\nautoStart: true\n",
		},
		{
			name: "a multiline script added",
			text: header + "autoStart: true\n",
			change: func(m *domain.Machine) {
				m.Layer.StartupScripts = []domain.Script{{Content: "echo a\necho b\n"}}
			},
			want: header + "autoStart: true\nstartupScripts:\n  - content: |\n      echo a\n      echo b\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := config.ParseMachine([]byte(tc.text))
			assert.NilError(t, err)
			tc.change(&m)

			out, err := config.EditMachine([]byte(tc.text), m)

			assert.NilError(t, err)
			assert.Equal(t, string(out), tc.want)
			assertSameMachine(t, out, m)
		})
	}
}

// Each change to a file using every field reads back as the changed
// Machine, and leaves the lines it does not change as they were.
func TestEditMachine_EveryFieldOfAFullFile(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/machine-full.yaml")
	assert.NilError(t, err)
	for name, change := range map[string]func(*domain.Machine){
		"display name": func(m *domain.Machine) { m.DisplayName = "其他" },
		"no identity":  func(m *domain.Machine) { m.Identity = nil },
		"memory":       func(m *domain.Machine) { m.Resources.Memory = must(domain.ParseSize("32GiB")) },
		"direct":       func(m *domain.Machine) { m.Egress = domain.DirectEgress() },
		"host access":  func(m *domain.Machine) { m.HostAccess = must(domain.NewHostAccess([]int{11434})) },
		"a port forward removed": func(m *domain.Machine) {
			m.PortForwards = m.PortForwards[1:]
		},
		"locale follows the host": func(m *domain.Machine) { m.Locale = domain.Locale{} },
		"a tool added": func(m *domain.Machine) {
			m.Tools = append(m.Tools, domain.ToolSelection{Name: must(domain.ParseToolName("bun"))})
		},
		"env":       func(m *domain.Machine) { m.Layer.Env = nil },
		"secrets":   func(m *domain.Machine) { m.Layer.Secrets = append(m.Layer.Secrets, "B") },
		"a mount":   func(m *domain.Machine) { m.Layer.Mounts[0].Sync = false },
		"scripts":   func(m *domain.Machine) { m.Layer.ProvisionScripts = nil },
		"startup":   func(m *domain.Machine) { m.Layer.StartupScripts[0].AsRoot = true },
		"idle stop": func(m *domain.Machine) { m.IdleStop = domain.Never },
		"all at once": func(m *domain.Machine) {
			m.DisplayName, m.AutoStart, m.Layer.Env = "", false, map[string]string{"A": "b"}
			m.Layer.Mounts = m.Layer.Mounts[:1]
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, err := config.ParseMachine(data)
			assert.NilError(t, err)
			change(&m)

			out, err := config.EditMachine(data, m)

			assert.NilError(t, err)
			assertSameMachine(t, out, m)
			assert.Assert(t, strings.Contains(string(out), "hostAccess: [11434, 5432]\n") || name == "host access", "%s", out)
			assert.Assert(t, strings.Contains(string(out), "    target: /work/app\n"), "%s", out)
		})
	}
}

func TestEditMachine_NewFileWritesOnlyWhatIsSet(t *testing.T) {
	t.Parallel()
	m := domain.NewMachine(must(domain.ParseMachineName("work")))
	m.DisplayName = "Work"
	m.Resources.CPUs = 2

	out, err := config.EditMachine(nil, m)

	assert.NilError(t, err)
	assert.Equal(t, string(out), header+"displayName: Work\nresources:\n  cpus: 2\n")
}

func TestEditMachine_FromATemplateKeepsWhatItWrites(t *testing.T) {
	t.Parallel()
	tpl := "apiVersion: cago/v1\nkind: Template\nname: team\ndescription:\n  en: For the team\n  zh: 团队\n# the default is enough\nresources:\n  cpus: 4\ntools:\n  - bun # fast\n"
	parsed, err := config.ParseTemplate([]byte(tpl))
	assert.NilError(t, err)
	m := parsed.Instantiate(must(domain.ParseMachineName("work")))

	out, err := config.EditMachine([]byte(tpl), m)

	assert.NilError(t, err)
	assert.Equal(t, string(out), header+"# the default is enough\nresources:\n  cpus: 4\ntools:\n  - bun # fast\n")
}

func TestEditIdentity_KeepsTheText(t *testing.T) {
	t.Parallel()
	text := "apiVersion: cago/v1\nkind: Identity\nname: me\n# who commits\ngit:\n  userName: 'Me' # my name\n"
	id, err := config.ParseIdentity([]byte(text))
	assert.NilError(t, err)
	id.Layer.Secrets = append(id.Layer.Secrets, "TOKEN")

	out, err := config.EditIdentity([]byte(text), id)

	assert.NilError(t, err)
	assert.Equal(t, string(out), text+"secrets:\n  - TOKEN\n")
}

func TestEditSettings_KeepsTheText(t *testing.T) {
	t.Parallel()
	text := "apiVersion: cago/v1\nkind: Settings\n# closest first\nimageMirrors:\n  - https://a.example/ # office\n"
	s, err := config.ParseSettings([]byte(text))
	assert.NilError(t, err)
	s.ImageMirrors = append(s.ImageMirrors, "https://b.example/")

	out, err := config.EditSettings([]byte(text), s)

	assert.NilError(t, err)
	assert.Equal(t, string(out), text+"  - https://b.example/\n")

	none, err := config.EditSettings(nil, domain.Settings{ImageMirrors: []string{"https://a.example/"}})
	assert.NilError(t, err)
	assert.Equal(t, string(none), "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://a.example/\n")
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// assertSameMachine checks that the file out configures m.
func assertSameMachine(t *testing.T, out []byte, m domain.Machine) {
	t.Helper()
	again, err := config.ParseMachine(out)
	assert.NilError(t, err, "%s", out)
	got, err := config.FormatMachine(again)
	assert.NilError(t, err)
	want, err := config.FormatMachine(m)
	assert.NilError(t, err)
	assert.Equal(t, string(got), string(want))
}
