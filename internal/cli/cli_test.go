// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/runtime/fake"
)

type rig struct {
	client  cagov1.CagoServiceClient
	runtime *fake.Runtime
	secrets *apptest.Secrets
	tty     bool // stdout is a terminal
	errTTY  bool // stderr is a terminal
	// terminal, if set, is stdin's terminal; term is TERM.
	terminal cli.Terminal
	term     string
	// whileEditing, if set, runs while the editor has the file open.
	whileEditing func(path string)
	// edit, if set, is the user's edit of the file; otherwise they change
	// "cpus: 4" to "cpus: 2".
	edit func(doc string) string
}

func newRig(t *testing.T) rig {
	t.Helper()
	return newRigOn(t, apptest.Host{})
}

func newRigOn(t *testing.T, host apptest.Host) rig {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{Host: host})
	return rig{client: d.Client, runtime: d.Runtime, secrets: d.Secrets}
}

type result struct {
	code           int
	stdout, stderr string
}

// run executes the CLI with args, in English unless lang is given.
func (r rig) run(t *testing.T, stdin string, lang i18n.Lang, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.Env{
		Args:           args,
		Stdin:          strings.NewReader(stdin),
		Stdout:         &stdout,
		Stderr:         &stderr,
		Cwd:            `C:\Users\me`,
		Lang:           lang,
		StdoutTerminal: r.tty,
		StderrTerminal: r.errTTY,
		Terminal:       r.terminal,
		Term:           r.term,
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
			return r.client, func() {}, nil
		},
		Edit: func(path string) error {
			if r.whileEditing != nil {
				r.whileEditing(path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if r.edit != nil {
				return os.WriteFile(path, []byte(r.edit(string(data))), 0o600)
			}
			return os.WriteFile(path, bytes.Replace(data, []byte("cpus: 4"), []byte("cpus: 2"), 1), 0o600)
		},
	})
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func TestCreateAndList(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	res := r.run(t, "", i18n.English, "create", "work", "--template", "claude-code-dev")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "work"), res.stdout)

	res = r.run(t, "", i18n.English, "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "NAME"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "work"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "never started"), res.stdout)

	res = r.run(t, "", i18n.Chinese, "ls")
	assert.Assert(t, strings.Contains(res.stdout, "名称"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "从未启动"), res.stdout)
}

func TestListWhileStartingAndStopping(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	var english, chinese string
	r.runtime.Meanwhile(func() {
		english = r.run(t, "", i18n.English, "ls").stdout
		chinese = r.run(t, "", i18n.Chinese, "ls").stdout
	})

	assert.Equal(t, r.run(t, "", i18n.English, "start", "work").code, 0)
	assert.Assert(t, strings.Contains(english, "starting"), english)
	assert.Assert(t, strings.Contains(chinese, "启动中"), chinese)

	assert.Equal(t, r.run(t, "", i18n.English, "stop", "work").code, 0)
	assert.Assert(t, strings.Contains(english, "stopping"), english)
	assert.Assert(t, strings.Contains(chinese, "停止中"), chinese)
}

func TestCatalogDescriptionsInTheLanguage(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	res := r.run(t, "", i18n.English, "tool", "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "CJK fonts"), res.stdout)
	res = r.run(t, "", i18n.Chinese, "tool", "ls")
	assert.Assert(t, strings.Contains(res.stdout, "中日韩字体"), res.stdout)

	res = r.run(t, "", i18n.English, "template", "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "Claude Code development"), res.stdout)
	res = r.run(t, "", i18n.Chinese, "template", "ls")
	assert.Assert(t, strings.Contains(res.stdout, "Claude Code 开发环境"), res.stdout)
}

func TestMachineFirstExec(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	assert.Equal(t, r.run(t, "", i18n.English, "start", "work").code, 0) // no start's progress
	r.runtime.SetExecHandler(func(command []string, stdio app.ExecIO) int {
		in, _ := io.ReadAll(stdio.Stdin)
		_, _ = stdio.Stdout.Write([]byte(strings.Join(command, " ") + ":" + string(in)))
		_, _ = stdio.Stderr.Write([]byte("warn"))
		return 5
	})

	res := r.run(t, "input", i18n.English, "work", "claude", "--help")
	assert.Equal(t, res.code, 5, "the command's exit code: %s", res.stderr)
	assert.Equal(t, res.stdout, "claude --help:input")
	assert.Equal(t, res.stderr, "warn")

	res = r.run(t, "", i18n.English, "run", "work", "--", "ls", "-la")
	assert.Equal(t, res.code, 5)
	assert.Equal(t, res.stdout, "ls -la:")

	res = r.run(t, "", i18n.English, "work", "--", "ls", "-la")
	assert.Equal(t, res.code, 5)
	assert.Equal(t, res.stdout, "ls -la:", "a leading -- only separates, as in cago run")

	res = r.run(t, "", i18n.English, "work", "echo", "--", "x")
	assert.Equal(t, res.stdout, "echo -- x:", "a later -- is the command's")
}

func TestUnknownMachineIsALocalizedError(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res := r.run(t, "", i18n.English, "ghost", "true")
	assert.Equal(t, res.code, 1)
	assert.Equal(t, res.stderr, "Machine ghost does not exist.\n")

	res = r.run(t, "", i18n.Chinese, "ghost", "true")
	assert.Equal(t, res.stderr, "机器 ghost 不存在。\n")

	res = r.run(t, "", i18n.Chinese, "create", "ls")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "保留"), res.stderr)
}

func TestTooLittleMemoryIsALocalizedError(t *testing.T) {
	t.Parallel()
	r := newRigOn(t, apptest.Host{FreeMemory: domain.MiB(3000)})
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "", i18n.English, "work", "true")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "work needs 4GiB of memory, but only 3000MiB is free"), res.stderr)

	res = r.run(t, "", i18n.Chinese, "work", "true")
	assert.Assert(t, strings.Contains(res.stderr, "work 需要 4GiB 内存，但宿主机只剩 3000MiB 可用"), res.stderr)
}

func TestPorts(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "", i18n.English, "ports", "work")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "Machine work is not running"), res.stderr)

	assert.Equal(t, r.run(t, "", i18n.English, "work", "true").code, 0) // starts it
	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	r.runtime.SetPorts(work, []app.PortStatus{
		{Protocol: "tcp", Guest: "0.0.0.0:3000", Host: "127.0.0.1:52011"},
		{Protocol: "tcp", Guest: "0.0.0.0:5432", Host: "127.0.0.1:15432", Error: "address already in use"},
	})
	res = r.run(t, "", i18n.English, "ports", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	lines := strings.Split(strings.TrimSpace(res.stdout), "\n")
	assert.Equal(t, len(lines), 3, res.stdout)
	assert.Assert(t, strings.Fields(lines[0])[0] == "PROTOCOL", res.stdout)
	assert.DeepEqual(t, strings.Fields(lines[1]), []string{"tcp", "0.0.0.0:3000", "127.0.0.1:52011"})
	assert.Assert(t, strings.Contains(lines[2], "127.0.0.1:15432") && strings.Contains(lines[2], "failed: address already in use"), lines[2])

	res = r.run(t, "", i18n.Chinese, "ports", "work")
	assert.Assert(t, strings.Contains(res.stdout, "失败：address already in use"), res.stdout)

	res = r.run(t, "", i18n.English, "ports", "ghost")
	assert.Assert(t, strings.Contains(res.stderr, "does not exist"), res.stderr)
}

func TestSetup_NothingToDoOffLinux(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "linux" {
		t.Skip("on Linux it needs root and AppArmor; internal/hostsetup tests it")
	}
	r := newRig(t)
	res := r.run(t, "", i18n.English, "setup")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "This host needs no setup."), res.stdout)
	res = r.run(t, "", i18n.Chinese, "setup")
	assert.Assert(t, strings.Contains(res.stdout, "这台宿主机不需要额外设置。"), res.stdout)
}

func TestStorageMove(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	assert.Equal(t, r.run(t, "", i18n.English, "work", "true").code, 0) // starts it
	big := filepath.Join(t.TempDir(), "CagoData")

	res := r.run(t, "", i18n.English, "storage", "move", big)
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "Stop these machines first: work"), res.stderr)
	res = r.run(t, "", i18n.Chinese, "storage", "move", big)
	assert.Assert(t, strings.Contains(res.stderr, "请先停止这些机器：work"), res.stderr)

	assert.Equal(t, r.run(t, "", i18n.English, "stop", "work").code, 0)
	res = r.run(t, "", i18n.English, "storage", "move", big)
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "Moved the images and machine disks to "+big), res.stdout)

	// Where it is now, or inside it: refused.
	res = r.run(t, "", i18n.English, "storage", "move", big)
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "The storage is already in "+big+"."), res.stderr)
	inside := filepath.Join(big, "lima", "x")
	res = r.run(t, "", i18n.English, "storage", "move", inside)
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr,
		inside+" is inside the storage's folder "+big+": choose a folder outside it."), res.stderr)
	res = r.run(t, "", i18n.Chinese, "storage", "move", inside)
	assert.Assert(t, strings.Contains(res.stderr, inside+" 在存放位置的文件夹 "+big+" 里面：请选择它外面的文件夹。"), res.stderr)

	// A folder already holding a storage's lima or images: said as the
	// UI's check before the move says it.
	taken := t.TempDir()
	occupied, err := domain.ParseHostPath(filepath.Join(taken, "images"))
	assert.NilError(t, err)
	r.runtime.FailMoveStorage(&domain.StorageMoveError{Reason: domain.StorageMoveOccupied, Occupied: occupied})
	res = r.run(t, "", i18n.Chinese, "storage", "move", taken)
	assert.Equal(t, res.code, 1)
	assert.Equal(t, res.stderr, filepath.Join(taken, "images")+" 已经存在：请选择不含 lima 和 images 的文件夹。\n")
	res = r.run(t, "", i18n.English, "storage", "move", taken)
	assert.Equal(t, res.stderr, filepath.Join(taken, "images")+" already exists: choose a folder without lima or images in it.\n")
}

func TestMountSync(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "", i18n.English, "sync", "work")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "Machine work is not running"), res.stderr)

	assert.Equal(t, r.run(t, "", i18n.English, "work", "true").code, 0) // starts it
	res = r.run(t, "", i18n.English, "sync", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stdout, "no synced mounts"), res.stdout)

	work, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	r.runtime.SetSync(work, []app.MountSyncStatus{
		{
			Target:    "/work/app",
			State:     "Watching for changes",
			Conflicts: []string{"notes.txt", "src/app.go"},
			Problems:  []string{"bad\x01name: invalid file name"},
		},
		{Target: "/home/cago/docs", State: "Scanning files", Progress: "3/10 files"},
	})
	res = r.run(t, "", i18n.English, "sync", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	for _, want := range []string{
		"/work/app", "Watching for changes", "notes.txt", "src/app.go", "Changed on both sides", "invalid file name",
		"/home/cago/docs", "Scanning files", "3/10 files",
	} {
		assert.Assert(t, strings.Contains(res.stdout, want), "%q missing:\n%s", want, res.stdout)
	}

	res = r.run(t, "", i18n.Chinese, "sync", "work")
	assert.Assert(t, strings.Contains(res.stdout, "两边都改过"), res.stdout)
}

func TestProxyPassword(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "pw\n", i18n.English, "secret", "set", "--proxy", "work")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "work has no proxy with a username"), res.stderr)
	res = r.run(t, "pw\n", i18n.Chinese, "secret", "set", "--proxy", "work")
	assert.Assert(t, strings.Contains(res.stderr, "机器 work 没有配置带用户名的代理"), res.stderr)

	cfg, err := r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	doc := cfg.GetYaml() + "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	_, err = r.client.ApplyMachineConfig(t.Context(), &cagov1.ApplyMachineConfigRequest{Yaml: doc})
	assert.NilError(t, err)

	res = r.run(t, "hunter2\n", i18n.English, "secret", "set", "--proxy", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.DeepEqual(t, r.secrets.All(), map[string]string{"proxy/work/password": "hunter2"})
	assert.Assert(t, !strings.Contains(res.stdout+res.stderr, "hunter2"))

	res = r.run(t, "", i18n.English, "secret", "rm", "--proxy", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, len(r.secrets.All()), 0)

	res = r.run(t, "", i18n.English, "secret", "set", "--proxy", "--identity", "work")
	assert.Equal(t, res.code, 2, "--proxy and --identity exclude each other: %s", res.stderr)
}

func TestIdentityList_ShowsTheDescription(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "identity", "create", "work").code, 0)
	assert.Equal(t, r.run(t, "", i18n.English, "identity", "create", "home").code, 0)
	_, err := r.client.ApplyIdentityConfig(t.Context(), &cagov1.ApplyIdentityConfigRequest{
		Yaml: "apiVersion: cago/v1\nkind: Identity\nname: work\ndescription: Company account\nsecrets: [GH_TOKEN]\n",
	})
	assert.NilError(t, err)

	res := r.run(t, "", i18n.English, "identity", "ls")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, ""+
		"NAME  DESCRIPTION      SECRETS   MOUNTS\n"+
		"home  -                -         0\n"+
		"work  Company account  GH_TOKEN  0\n")

	res = r.run(t, "", i18n.Chinese, "identity", "ls")
	header, _, _ := strings.Cut(res.stdout, "\n")
	assert.DeepEqual(t, strings.Fields(header), []string{"名称", "说明", "机密", "挂载"})
}

func TestTables_AlignChineseByDisplayWidth(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "identity", "create", "work").code, 0)
	assert.Equal(t, r.run(t, "", i18n.English, "identity", "create", "home").code, 0)
	_, err := r.client.ApplyIdentityConfig(t.Context(), &cagov1.ApplyIdentityConfigRequest{
		Yaml: "apiVersion: cago/v1\nkind: Identity\nname: work\ndescription: 公司账号\nsecrets: [GH_TOKEN]\n",
	})
	assert.NilError(t, err)

	res := r.run(t, "", i18n.Chinese, "identity", "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, ""+
		"名称  说明      机密      挂载\n"+
		"home  -         -         0\n"+
		"work  公司账号  GH_TOKEN  0\n")

	res = r.run(t, "", i18n.English, "identity", "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, ""+
		"NAME  DESCRIPTION  SECRETS   MOUNTS\n"+
		"home  -            -         0\n"+
		"work  公司账号     GH_TOKEN  0\n")

	_, err = r.client.ApplyIdentityConfig(t.Context(), &cagov1.ApplyIdentityConfigRequest{
		Yaml: "apiVersion: cago/v1\nkind: Identity\nname: work\ndescription: 公司 Company 账号\nsecrets: [GH_TOKEN]\n",
	})
	assert.NilError(t, err)
	res = r.run(t, "", i18n.Chinese, "identity", "ls")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, ""+
		"名称  说明               机密      挂载\n"+
		"home  -                  -         0\n"+
		"work  公司 Company 账号  GH_TOKEN  0\n")
}

func TestSecretValueComesFromStdinOnly(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "sk-from-stdin\n", i18n.English, "secret", "set", "work", "GH_TOKEN")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, r.secrets.All()["machine/work/GH_TOKEN"], "sk-from-stdin", "the trailing newline is dropped")
	assert.Assert(t, !strings.Contains(res.stdout+res.stderr, "sk-from-stdin"))

	res = r.run(t, "", i18n.English, "secret", "set", "work", "GH_TOKEN", "sk-on-the-command-line")
	assert.Equal(t, res.code, 2, "a value on the command line would end up in shell history")
}

func TestSecret_WithoutACredentialStoreSaysHowToFixIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.secrets.Fail(&app.SecretStoreError{Check: domain.HostCheck{
		Name: "secret-service", Status: domain.HostCheckFailed, Reason: domain.SecretServiceMissing,
	}})

	res := r.run(t, "sk\n", i18n.English, "secret", "set", "work", "GH_TOKEN")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr,
		"Cago cannot reach the host's credential store, where it keeps Secrets. Secret Service: there is no Secret Service on the D-Bus session bus. "+
			"Cago keeps Secrets only there, never in plain files: install one, such as GNOME Keyring, then log in again. "+
			"Run cago doctor for how to fix it."), res.stderr)

	res = r.run(t, "", i18n.Chinese, "secret", "rm", "--proxy", "work")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr,
		"Cago 无法访问宿主机的凭据存储，机密保存在其中。Secret Service：D-Bus 会话总线上没有 Secret Service。"+
			"Cago 只把机密保存在其中，不会退回明文文件：请安装一个（例如 GNOME Keyring），然后重新登录。"+
			"运行 cago doctor 查看修复方法。"), res.stderr)
}

func TestEdit(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	var edited string
	r.edit = func(doc string) string {
		edited = "# for the build\n" + doc + "resources:\n  cpus: 2 # enough\nworkdir: '/src'\n"
		return edited
	}

	res := r.run(t, "", i18n.English, "edit", "work")
	assert.Equal(t, res.code, 0, res.stderr)

	cfg, err := r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, cfg.GetYaml(), edited, "saved as written: comments, quotes, no defaults")

	// Edited again, the file opens as it was saved.
	r.edit = func(doc string) string {
		assert.Equal(t, doc, edited)
		return strings.Replace(doc, "cpus: 2", "cpus: 3", 1)
	}
	res = r.run(t, "", i18n.English, "edit", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	cfg, err = r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, cfg.GetYaml(), strings.Replace(edited, "cpus: 2", "cpus: 3", 1))
}

// An edit that drops the proxy deletes its password; one that cannot is
// saved all the same, with a warning saying how to remove it by hand.
func TestEdit_WarnsOfAProxyPasswordLeft(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.edit = func(doc string) string {
		return doc + "egress:\n  mode: proxy\n  proxy: http://alice@proxy.example:3128\n"
	}
	assert.Equal(t, r.run(t, "", i18n.English, "edit", "work").code, 0)
	assert.Equal(t, r.run(t, "hunter2\n", i18n.English, "secret", "set", "--proxy", "work").code, 0)
	r.secrets.Fail(errors.New("locked"))
	r.edit = func(doc string) string {
		return strings.Replace(doc, "mode: proxy\n  proxy: http://alice@proxy.example:3128", "mode: direct", 1)
	}

	res := r.run(t, "", i18n.Chinese, "edit", "work")

	assert.Equal(t, res.code, 0, res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, "机器 work 的设置已保存，但新设置不再使用的旧代理密码没能删除："), res.stderr)
	assert.Assert(t, strings.Contains(res.stderr, "proxy/work/"), res.stderr)
	cfg, err := r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(cfg.GetYaml(), "mode: direct"), cfg.GetYaml())
}

// keptFile finds the path of the file `cago edit` keeps the edits in.
var keptFile = regexp.MustCompile(`\S+cago-\S+?\.yaml`)

func TestEdit_RefusesToOverwriteAChangeMadeMeanwhile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lang  i18n.Lang
		args  []string
		scope *cagov1.SecretScope
		want  string
	}{
		{
			lang: i18n.English, args: []string{"edit", "work"},
			scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "work"}},
			want:  "work was changed elsewhere while you edited it",
		},
		{
			lang: i18n.Chinese, args: []string{"edit", "--identity", "team"},
			scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: "team"}},
			want:  "在你编辑期间，team 在别处被修改过",
		},
	} {
		r := newRig(t)
		assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
		_, err := r.client.CreateIdentity(t.Context(), &cagov1.CreateIdentityRequest{Name: "team"})
		assert.NilError(t, err)
		r.whileEditing = func(path string) {
			set, err := r.client.SetSecret(t.Context(), &cagov1.SetSecretRequest{Scope: tc.scope, Name: "TOKEN", Value: "v"})
			assert.NilError(t, err)
			assert.DeepEqual(t, set.GetSecrets(), []string{"TOKEN"})
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
			assert.NilError(t, err)
			_, err = f.WriteString("# my edit\n")
			assert.NilError(t, err)
			assert.NilError(t, f.Close())
		}

		res := r.run(t, "", tc.lang, tc.args...)

		assert.Equal(t, res.code, 1)
		assert.Assert(t, strings.Contains(res.stderr, tc.want), res.stderr)
		path := keptFile.FindString(res.stdout)
		assert.Assert(t, path != "", res.stdout)
		kept, err := os.ReadFile(path)
		assert.NilError(t, err, "the edits are kept: %s", res.stdout)
		t.Cleanup(func() { _ = os.Remove(path) })
		assert.Assert(t, strings.Contains(string(kept), "# my edit"))
		if tc.scope.GetMachine() != "" {
			cfg, err := r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
			assert.NilError(t, err)
			assert.Assert(t, strings.Contains(cfg.GetYaml(), "TOKEN"), "the Secret stays: %s", cfg.GetYaml())
		} else {
			cfg, err := r.client.GetIdentityConfig(t.Context(), &cagov1.GetIdentityConfigRequest{Name: "team"})
			assert.NilError(t, err)
			assert.Assert(t, strings.Contains(cfg.GetYaml(), "TOKEN"), "the Secret stays: %s", cfg.GetYaml())
		}
	}
}

func TestEverySubcommandIsAReservedMachineName(t *testing.T) {
	t.Parallel()
	reserved := map[string]bool{}
	for _, n := range domain.ReservedMachineNames() {
		reserved[n] = true
	}
	for _, name := range cli.Subcommands() {
		assert.Assert(t, reserved[name], "subcommand %q must be reserved in domain (ADR-0011)", name)
	}
}

func TestDoctor_FailedCheckShowsTheFixAndExitsNonZero(t *testing.T) {
	t.Parallel()
	r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{
		{
			Name: "qemu", Status: domain.HostCheckFailed, Reason: "qemu/too-old",
			Details: map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "7.2.0"},
			Fix: []domain.HostFix{
				{Label: "Debian, Ubuntu", Command: "sudo apt install qemu-system-x86 qemu-utils ovmf"},
				{Label: "Fedora", Command: "sudo dnf install qemu-kvm"},
			},
		},
	}})

	res := r.run(t, "", i18n.English, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[FAIL] QEMU: qemu-system-x86_64 6.2.0 is too old; Cago needs 7.2.0 or later.
    To fix it, run the command for your system:
      Debian, Ubuntu: sudo apt install qemu-system-x86 qemu-utils ovmf
      Fedora: sudo dnf install qemu-kvm

1 check failed: machines cannot run until it is fixed.
`)

	res = r.run(t, "", i18n.Chinese, "doctor")

	assert.Equal(t, res.code, 1, res.stderr)
	assert.Equal(t, res.stdout, `[失败] QEMU：qemu-system-x86_64 的版本 6.2.0 太旧，Cago 需要 7.2.0 或更新的版本。
    修复方法，运行与你的系统对应的命令：
      Debian, Ubuntu：sudo apt install qemu-system-x86 qemu-utils ovmf
      Fedora：sudo dnf install qemu-kvm

有 1 项检查失败，修复之前无法运行机器。
`)
}

// cagod's Host Check reasons are domain's; the CLI must describe each, in
// both languages, not show its code as it does a newer cagod's.
func TestDoctor_DescribesEveryReason(t *testing.T) {
	t.Parallel()
	for _, reason := range domain.HostCheckReasons() {
		name, _, _ := strings.Cut(string(reason), "/")
		r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{{
			Name: name, Status: domain.HostCheckWarning, Reason: reason,
			Details: map[string]string{"error": "boom", "dir": `C:\Cago\qemu`},
		}}})
		for _, lang := range []i18n.Lang{i18n.English, i18n.Chinese} {
			res := r.run(t, "", lang, "doctor")
			assert.Assert(t, !strings.Contains(res.stdout, string(reason)), "%s is not described: %s", reason, res.stdout)
			assert.Assert(t, !strings.Contains(res.stdout, "%!"), "%s takes other details: %s", reason, res.stdout)
		}
	}
}

func TestDoctor_EachOutcome(t *testing.T) {
	t.Parallel()
	missing := domain.HostCheck{
		Name: "qemu", Status: domain.HostCheckFailed, Reason: "qemu/missing",
		Details: map[string]string{"binary": "qemu-system-aarch64"},
	}
	unknown := domain.HostCheck{
		Name: "qemu", Status: domain.HostCheckWarning, Reason: "qemu/unknown-version",
		Details: map[string]string{"binary": "qemu-system-x86_64", "minimum": "7.2.0"},
	}
	passed := domain.HostCheck{
		Name: "qemu", Status: domain.HostCheckPassed, Reason: "qemu/ok",
		Details: map[string]string{"binary": "qemu-system-x86_64", "version": "8.2.2"},
	}
	// A check this CLI does not know yet, from a newer cagod.
	newer := domain.HostCheck{
		Name: "gpu", Status: domain.HostCheckWarning, Reason: "gpu/old-driver",
		Details: map[string]string{"driver": "535"},
	}
	tests := []struct {
		name     string
		check    domain.HostCheck
		lang     i18n.Lang
		wantCode int
		want     string
	}{
		{"missing", missing, i18n.English, 1, "[FAIL] QEMU: qemu-system-aarch64 is not installed.\n\n1 check failed: machines cannot run until it is fixed.\n"},
		{"missing zh", missing, i18n.Chinese, 1, "[失败] QEMU：没有安装 qemu-system-aarch64。\n\n有 1 项检查失败，修复之前无法运行机器。\n"},
		{
			"unknown version", unknown, i18n.English, 0,
			"[WARN] QEMU: could not tell the version of qemu-system-x86_64; Cago needs 7.2.0 or later.\n\nNo check failed; see the warnings above.\n",
		},
		{
			"unknown version zh", unknown, i18n.Chinese, 0,
			"[警告] QEMU：无法确定 qemu-system-x86_64 的版本，Cago 需要 7.2.0 或更新的版本。\n\n没有检查失败，请留意上面的警告。\n",
		},
		{"passed", passed, i18n.English, 0, "[ok] QEMU: qemu-system-x86_64 8.2.2\n\nAll checks passed.\n"},
		{"passed zh", passed, i18n.Chinese, 0, "[通过] QEMU：qemu-system-x86_64 8.2.2\n\n全部检查通过。\n"},
		{"unknown to this CLI", newer, i18n.English, 0, "[WARN] gpu: gpu/old-driver (driver=535)\n\nNo check failed; see the warnings above.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{tt.check}})
			res := r.run(t, "", tt.lang, "doctor")
			assert.Equal(t, res.code, tt.wantCode, res.stderr)
			assert.Equal(t, res.stdout, tt.want)
		})
	}
}

// doctorSays runs `cago doctor` on a host with the single check, in lang.
func doctorSays(t *testing.T, check domain.HostCheck, lang i18n.Lang) string {
	t.Helper()
	r := newRigOn(t, apptest.Host{Checks: []domain.HostCheck{check}})
	return r.run(t, "", lang, "doctor").stdout
}

func TestDoctor_KVM(t *testing.T) {
	t.Parallel()
	noAccess := domain.HostCheck{
		Name: "kvm", Status: domain.HostCheckFailed, Reason: "kvm/no-access",
		Fix: []domain.HostFix{{Label: "Linux", Command: "sudo usermod -aG kvm $USER"}},
	}
	missing := domain.HostCheck{
		Name: "kvm", Status: domain.HostCheckFailed, Reason: "kvm/missing",
		Fix: []domain.HostFix{{Label: "Intel", Command: "sudo modprobe kvm_intel"}},
	}
	broken := domain.HostCheck{
		Name: "kvm", Status: domain.HostCheckFailed, Reason: "kvm/error",
		Details: map[string]string{"error": "open /dev/kvm: device or resource busy"},
	}
	passed := domain.HostCheck{Name: "kvm", Status: domain.HostCheckPassed, Reason: "kvm/ok"}

	assert.Equal(t, doctorSays(t, noAccess, i18n.English),
		`[FAIL] KVM: you cannot open /dev/kvm. Add yourself to the kvm group, then log out and in again: a new group applies from the next login.
    To fix it, run the command for your system:
      Linux: sudo usermod -aG kvm $USER

1 check failed: machines cannot run until it is fixed.
`)
	assert.Equal(t, doctorSays(t, noAccess, i18n.Chinese),
		`[失败] KVM：当前用户无法打开 /dev/kvm。请把自己加入 kvm 组，然后注销并重新登录：新加入的组从下次登录起才生效。
    修复方法，运行与你的系统对应的命令：
      Linux：sudo usermod -aG kvm $USER

有 1 项检查失败，修复之前无法运行机器。
`)
	assert.Assert(t, strings.HasPrefix(doctorSays(t, missing, i18n.English),
		"[FAIL] KVM: /dev/kvm does not exist. Turn on hardware virtualization (Intel VT-x or AMD-V) in the firmware settings and load KVM's module; if this host is itself a virtual machine, turn on nested virtualization.\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, missing, i18n.Chinese),
		"[失败] KVM：/dev/kvm 不存在。请在固件设置中开启硬件虚拟化（Intel VT-x 或 AMD-V）并加载 KVM 模块；如果这台宿主机本身是虚拟机，请开启嵌套虚拟化。\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, broken, i18n.English),
		"[FAIL] KVM: cannot use /dev/kvm: open /dev/kvm: device or resource busy\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, broken, i18n.Chinese),
		"[失败] KVM：无法使用 /dev/kvm：open /dev/kvm: device or resource busy\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.English), "[ok] KVM: /dev/kvm is usable\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.Chinese), "[通过] KVM：/dev/kvm 可以使用\n"))
}

func TestDoctor_Virtiofsd(t *testing.T) {
	t.Parallel()
	const denied = "virtiofsd cannot run here: Error entering sandbox"
	apparmor := domain.HostCheck{
		Name: "virtiofsd", Status: domain.HostCheckWarning, Reason: "virtiofsd/apparmor",
		Details: map[string]string{"error": denied},
		Fix:     []domain.HostFix{{Label: "AppArmor", Command: "sudo cago setup"}},
	}
	sandbox := domain.HostCheck{
		Name: "virtiofsd", Status: domain.HostCheckWarning, Reason: "virtiofsd/sandbox",
		Details: map[string]string{"error": denied},
	}
	missing := domain.HostCheck{
		Name: "virtiofsd", Status: domain.HostCheckWarning, Reason: "virtiofsd/missing",
		Details: map[string]string{"error": "fork/exec /opt/cago/virtiofsd: no such file or directory"},
	}
	passed := domain.HostCheck{Name: "virtiofsd", Status: domain.HostCheckPassed, Reason: "virtiofsd/ok"}

	assert.Equal(t, doctorSays(t, apparmor, i18n.English),
		`[WARN] virtiofsd: AppArmor keeps Cago's virtiofsd from starting its sandbox, so Mounts are shared over SSHFS, which is slower. sudo cago setup installs an AppArmor profile that allows it for Cago's virtiofsd alone; restart cagod after running it. (virtiofsd cannot run here: Error entering sandbox)
    To fix it, run the command for your system:
      AppArmor: sudo cago setup

No check failed; see the warnings above.
`)
	assert.Equal(t, doctorSays(t, apparmor, i18n.Chinese),
		`[警告] virtiofsd：AppArmor 不允许 Cago 的 virtiofsd 启动沙箱，因此挂载改用较慢的 SSHFS 共享。sudo cago setup 会安装一份 AppArmor 配置，只允许 Cago 的 virtiofsd 启动沙箱；运行后请重启 cagod。（virtiofsd cannot run here: Error entering sandbox）
    修复方法，运行与你的系统对应的命令：
      AppArmor：sudo cago setup

没有检查失败，请留意上面的警告。
`)
	assert.Assert(t, strings.HasPrefix(doctorSays(t, sandbox, i18n.English),
		"[WARN] virtiofsd: Cago's virtiofsd cannot start its sandbox, so Mounts are shared over SSHFS, which is slower. (virtiofsd cannot run here: Error entering sandbox)\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, sandbox, i18n.Chinese),
		"[警告] virtiofsd：Cago 的 virtiofsd 无法启动沙箱，因此挂载改用较慢的 SSHFS 共享。（virtiofsd cannot run here: Error entering sandbox）\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, missing, i18n.English),
		"[WARN] virtiofsd: Cago's virtiofsd is missing, so Mounts are shared over SSHFS, which is slower. Install Cago from a release package. (fork/exec /opt/cago/virtiofsd: no such file or directory)\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, missing, i18n.Chinese),
		"[警告] virtiofsd：缺少 Cago 的 virtiofsd，因此挂载改用较慢的 SSHFS 共享。请用发布包安装 Cago。（fork/exec /opt/cago/virtiofsd: no such file or directory）\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.English), "[ok] virtiofsd: its sandbox can run\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.Chinese), "[通过] virtiofsd：沙箱可以运行\n"))
}

func TestDoctor_SecretService(t *testing.T) {
	t.Parallel()
	noBus := domain.HostCheck{
		Name: "secret-service", Status: domain.HostCheckFailed, Reason: "secret-service/no-session-bus",
		Details: map[string]string{"error": "dbus: couldn't determine address of session bus"},
	}
	missing := domain.HostCheck{
		Name: "secret-service", Status: domain.HostCheckFailed, Reason: "secret-service/missing",
		Fix: []domain.HostFix{{Label: "Debian, Ubuntu", Command: "sudo apt install gnome-keyring"}},
	}
	passed := domain.HostCheck{Name: "secret-service", Status: domain.HostCheckPassed, Reason: "secret-service/ok"}

	assert.Equal(t, doctorSays(t, missing, i18n.English),
		`[FAIL] Secret Service: there is no Secret Service on the D-Bus session bus. Cago keeps Secrets only there, never in plain files: install one, such as GNOME Keyring, then log in again.
    To fix it, run the command for your system:
      Debian, Ubuntu: sudo apt install gnome-keyring

1 check failed: machines cannot run until it is fixed.
`)
	assert.Equal(t, doctorSays(t, missing, i18n.Chinese),
		`[失败] Secret Service：D-Bus 会话总线上没有 Secret Service。Cago 只把机密保存在其中，不会退回明文文件：请安装一个（例如 GNOME Keyring），然后重新登录。
    修复方法，运行与你的系统对应的命令：
      Debian, Ubuntu：sudo apt install gnome-keyring

有 1 项检查失败，修复之前无法运行机器。
`)
	assert.Assert(t, strings.HasPrefix(doctorSays(t, noBus, i18n.English),
		"[FAIL] Secret Service: cannot reach the D-Bus session bus, where the Secret Service runs. Cago keeps Secrets only there, never in plain files. "+
			"Log in to a desktop session; on a server without one, start a shell with dbus-run-session -- bash, "+
			"unlock a keyring in it with gnome-keyring-daemon --unlock --components=secrets (it reads the password from standard input), "+
			"and run cago from that shell. (dbus: couldn't determine address of session bus)\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, noBus, i18n.Chinese),
		"[失败] Secret Service：无法连接 D-Bus 会话总线，Secret Service 运行在它上面。Cago 只把机密保存在其中，不会退回明文文件。"+
			"请登录桌面会话；没有桌面的服务器上，先用 dbus-run-session -- bash 打开一个 shell，"+
			"在其中用 gnome-keyring-daemon --unlock --components=secrets 解锁密钥环（它从标准输入读取密码），"+
			"再从这个 shell 运行 cago。（dbus: couldn't determine address of session bus）\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.English), "[ok] Secret Service: available on the session bus\n"))
	assert.Assert(t, strings.HasPrefix(doctorSays(t, passed, i18n.Chinese), "[通过] Secret Service：会话总线上可用\n"))
}

func TestDoctor_NothingToCheck(t *testing.T) {
	t.Parallel()
	r := newRig(t)

	res := r.run(t, "", i18n.English, "doctor")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "There is nothing to check on this host yet.\n")

	res = r.run(t, "", i18n.Chinese, "doctor")
	assert.Equal(t, res.stdout, "这台宿主机暂时没有需要检查的项。\n")
}

func TestVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res := r.run(t, "", i18n.English, "version")
	assert.Equal(t, res.code, 0)
	assert.Assert(t, strings.Contains(res.stdout, "1.2.3"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "2.0.0"), res.stdout)
}
