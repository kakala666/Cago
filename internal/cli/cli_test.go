// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/runtime/fake"
	"github.com/kakala666/cago/internal/server"
	"github.com/kakala666/cago/internal/store"
)

type rig struct {
	client  cagov1.CagoServiceClient
	runtime *fake.Runtime
	secrets *apptest.Secrets
	tty     bool // stdout is a terminal
}

func newRig(t *testing.T) rig {
	t.Helper()
	return newRigOn(t, apptest.Host{})
}

func newRigOn(t *testing.T, host apptest.Host) rig {
	t.Helper()
	st, err := store.Open(t.TempDir())
	assert.NilError(t, err)
	rt := fake.New()
	secrets := apptest.NewSecrets()
	svc := app.New(app.Deps{
		Store: st, Runtime: rt, Secrets: secrets, Images: apptest.Image{}, Host: host, Catalog: apptest.Catalog{},
	})
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	cagov1.RegisterCagoServiceServer(srv, server.New(svc, server.Versions{Cago: "1.2.3", Lima: "2.0.0"}))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufconn",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.NilError(t, err)
	t.Cleanup(func() { conn.Close() })
	return rig{client: cagov1.NewCagoServiceClient(conn), runtime: rt, secrets: secrets}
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
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
			return r.client, func() {}, nil
		},
		Edit: func(path string) error {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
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
	assert.Assert(t, strings.Contains(res.stdout, "not created"), res.stdout)

	res = r.run(t, "", i18n.Chinese, "ls")
	assert.Assert(t, strings.Contains(res.stdout, "名称"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "未创建"), res.stdout)
}

func TestMachineFirstExec(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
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
}

func TestUnknownMachineIsALocalizedError(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res := r.run(t, "", i18n.English, "ghost", "true")
	assert.Equal(t, res.code, 1)
	assert.Assert(t, strings.Contains(res.stderr, "does not exist"), res.stderr)

	res = r.run(t, "", i18n.Chinese, "ghost", "true")
	assert.Assert(t, strings.Contains(res.stderr, "不存在"), res.stderr)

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
	doc := strings.Replace(cfg.GetYaml(), "  mode: direct", "  mode: proxy\n  proxy: http://alice@proxy.example:3128", 1)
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

func TestEdit(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "", i18n.English, "edit", "work")
	assert.Equal(t, res.code, 0, res.stderr)

	cfg, err := r.client.GetMachineConfig(t.Context(), &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(cfg.GetYaml(), "cpus: 2"), cfg.GetYaml())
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

func TestVersion(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	res := r.run(t, "", i18n.English, "version")
	assert.Equal(t, res.code, 0)
	assert.Assert(t, strings.Contains(res.stdout, "1.2.3"), res.stdout)
	assert.Assert(t, strings.Contains(res.stdout, "2.0.0"), res.stdout)
}
