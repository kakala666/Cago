// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/app/apptest"
	"github.com/kakala666/cago/internal/cagodtest"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/i18n/reason"
	"github.com/kakala666/cago/internal/runtime/fake"
	"github.com/kakala666/cago/internal/store"
)

type env struct {
	client  cagov1.CagoServiceClient
	runtime *fake.Runtime
	secrets *apptest.Secrets
	store   *store.Store
}

func newEnv(t *testing.T) env {
	t.Helper()
	return newEnvOn(t, apptest.Host{})
}

func newEnvOn(t *testing.T, host apptest.Host) env {
	t.Helper()
	d := cagodtest.New(t, cagodtest.Options{Host: host})
	return env{client: d.Client, runtime: d.Runtime, secrets: d.Secrets, store: d.Store}
}

// errorInfo returns the status code and ErrorInfo of a gRPC error.
func errorInfo(t *testing.T, err error) (codes.Code, *errdetails.ErrorInfo) {
	t.Helper()
	st, ok := status.FromError(err)
	assert.Assert(t, ok, "not a gRPC status: %v", err)
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			assert.Equal(t, info.GetDomain(), "cago.v1")
			return st.Code(), info
		}
	}
	t.Fatalf("no ErrorInfo in %v", err) //nolint:forbidigo // need the details to continue
	return 0, nil
}

func TestVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	v, err := e.client.GetVersion(t.Context(), &cagov1.GetVersionRequest{})
	assert.NilError(t, err)
	assert.Equal(t, v.GetCago(), "1.2.3")
	assert.Equal(t, v.GetLima(), "2.0.0")
	// What a Machine that follows the host gets: apptest.Host's.
	assert.Equal(t, v.GetHostLanguage(), "zh_CN.UTF-8")
	assert.Equal(t, v.GetHostTimezone(), "Asia/Shanghai")
}

func TestCheckHost(t *testing.T) {
	t.Parallel()
	e := newEnvOn(t, apptest.Host{Checks: []domain.HostCheck{
		{
			Name: "qemu", Status: domain.HostCheckFailed, Reason: "qemu/too-old",
			Details: map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "7.2.0"},
			Fix:     []domain.HostFix{{Label: "Fedora", Command: "sudo dnf install qemu-kvm"}},
		},
		{Name: "kvm", Status: domain.HostCheckWarning, Reason: "kvm/slow"},
		{Name: "secrets", Status: domain.HostCheckPassed, Reason: "secrets/ok"},
	}})

	resp, err := e.client.CheckHost(t.Context(), &cagov1.CheckHostRequest{})

	assert.NilError(t, err)
	checks := resp.GetChecks()
	assert.Equal(t, len(checks), 3)
	qemu := checks[0]
	assert.Equal(t, qemu.GetName(), "qemu")
	assert.Equal(t, qemu.GetStatus(), cagov1.HostCheckStatus_HOST_CHECK_STATUS_FAIL)
	assert.Equal(t, qemu.GetReason(), "qemu/too-old")
	assert.DeepEqual(t, qemu.GetDetails(), map[string]string{"binary": "qemu-system-x86_64", "version": "6.2.0", "minimum": "7.2.0"})
	assert.Equal(t, len(qemu.GetFix()), 1)
	assert.Equal(t, qemu.GetFix()[0].GetLabel(), "Fedora")
	assert.Equal(t, qemu.GetFix()[0].GetCommand(), "sudo dnf install qemu-kvm")
	assert.Equal(t, checks[1].GetStatus(), cagov1.HostCheckStatus_HOST_CHECK_STATUS_WARN)
	assert.Equal(t, checks[2].GetStatus(), cagov1.HostCheckStatus_HOST_CHECK_STATUS_PASS)
}

func TestListMachines_StartingAndStopping(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	var during cagov1.MachineStatus
	e.runtime.Meanwhile(func() {
		list, err := e.client.ListMachines(ctx, &cagov1.ListMachinesRequest{})
		assert.NilError(t, err)
		during = list.GetMachines()[0].GetStatus()
	})

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, during, cagov1.MachineStatus_MACHINE_STATUS_STARTING)
	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, during, cagov1.MachineStatus_MACHINE_STATUS_STOPPING)
}

func TestMachineLifecycle(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	created, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "Work", Template: "claude-code-dev"})
	assert.NilError(t, err)
	assert.Equal(t, created.GetMachine().GetName(), "work")
	assert.Equal(t, created.GetMachine().GetStatus(), cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED)

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})
	assert.NilError(t, err)
	list, err := e.client.ListMachines(ctx, &cagov1.ListMachinesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetMachines()), 1)
	m := list.GetMachines()[0]
	assert.Equal(t, m.GetStatus(), cagov1.MachineStatus_MACHINE_STATUS_RUNNING)
	assert.Equal(t, m.GetCpus(), int32(4))
	assert.Equal(t, m.GetMemory(), "4GiB")
	assert.Equal(t, m.GetEgressMode(), "direct")
	assert.Assert(t, slices.Contains(m.GetTools(), "claude-code"), "tools: %v", m.GetTools())

	_, err = e.client.StopMachine(ctx, &cagov1.StopMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.DeleteMachine(ctx, &cagov1.DeleteMachineRequest{Name: "work"})
	assert.NilError(t, err)
	list, err = e.client.ListMachines(ctx, &cagov1.ListMachinesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(list.GetMachines()), 0)
}

func TestErrorsCarryCodesAndReasons(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "ls"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "machine-name/reserved")

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "ghost"})
	code, info = errorInfo(t, err)
	assert.Equal(t, code, codes.NotFound)
	assert.Equal(t, info.GetReason(), "not-found")

	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	_, err = e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	code, _ = errorInfo(t, err)
	assert.Equal(t, code, codes.AlreadyExists)

	_, err = e.client.CreateSnapshot(ctx, &cagov1.CreateSnapshotRequest{Machine: "work", Snapshot: "s1"})
	code, info = errorInfo(t, err)
	assert.Equal(t, code, codes.FailedPrecondition)
	assert.Equal(t, info.GetReason(), "machine-state")
	assert.Equal(t, info.GetMetadata()["status"], "not-created")
}

func TestStartRefusingAReadOnlyMountNamesIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	e.runtime.FailStart(&app.ReadOnlyMountError{Machine: "work", Target: "/work/docs"})

	_, err = e.client.StartMachine(ctx, &cagov1.StartMachineRequest{Name: "work"})

	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.FailedPrecondition)
	assert.Equal(t, info.GetReason(), "read-only-mount")
	assert.DeepEqual(t, info.GetMetadata(), map[string]string{"machine": "work", "target": "/work/docs"})
}

func TestMachineConfig_GetEditApply(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)

	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Assert(t, strings.Contains(got.GetYaml(), "kind: Machine"))
	assert.Equal(t, got.GetYaml(), "apiVersion: cago/v1\nkind: Machine\nname: work\n", "no defaults written")
	edited := "# mine\r\n" + got.GetYaml() + "resources:\n  cpus: 2 # enough"
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: edited})
	assert.NilError(t, err)
	got, err = e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), "# mine\napiVersion: cago/v1\nkind: Machine\nname: work\nresources:\n  cpus: 2 # enough\n",
		"as written, its lines ending in \\n")

	bad := got.GetYaml() + "egress:\n  mode: vpn\n"
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: bad})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "egress/unknown-mode")
	assert.Equal(t, info.GetMetadata()["field"], "egress.mode")

	// A disk that shrinks: the field is named, though no file error.
	shrunk := strings.Replace(got.GetYaml(), "cpus: 2 # enough", "cpus: 2\n  disk: 50GiB", 1)
	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: shrunk})
	_, info = errorInfo(t, err)
	assert.Equal(t, info.GetReason(), "resources/disk-shrink")
	assert.Equal(t, info.GetMetadata()["field"], "resources.disk")
}

func TestSettings_GetEditApply(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	got, err := e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), "apiVersion: cago/v1\nkind: Settings\n")
	configDir := got.GetStorageDir()
	assert.Assert(t, filepath.IsAbs(configDir), "the configuration directory by default, got %q", configDir)

	_, err = e.client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{
		Yaml: "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://mirror.example/cago/\n",
	})
	assert.NilError(t, err)
	got, err = e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), "apiVersion: cago/v1\nkind: Settings\nimageMirrors:\n  - https://mirror.example/cago/\n")

	// Moved elsewhere, the storage shows; applying it unchanged is fine.
	big := filepath.Join(t.TempDir(), "CagoData")
	_, err = e.client.MoveStorage(ctx, &cagov1.MoveStorageRequest{Dir: big})
	assert.NilError(t, err)
	got, err = e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetStorageDir(), big)
	assert.Assert(t, strings.Contains(got.GetYaml(), "storage: "+filepath.ToSlash(big)), got.GetYaml())
	_, err = e.client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: got.GetYaml()})
	assert.NilError(t, err)
	assert.Equal(t, len(e.runtime.Moves()), 1)
}

func TestPlanStorageMove(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	got, err := e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	to := filepath.Join(t.TempDir(), "CagoData")
	e.runtime.SetStoragePlan(app.StorageMovePlan{Size: 3 << 30, Measured: true}, nil)

	plan, err := e.client.PlanStorageMove(ctx, &cagov1.PlanStorageMoveRequest{Dir: to})

	assert.NilError(t, err)
	assert.Equal(t, plan.GetFrom(), got.GetStorageDir())
	assert.Equal(t, plan.GetTo(), to)
	assert.Assert(t, !plan.GetSameDisk())
	assert.Equal(t, plan.GetSize(), int64(3<<30))
	assert.Assert(t, plan.GetMeasured())
	assert.Equal(t, len(e.runtime.Moves()), 0, "nothing moved")

	// Refused as a move is, with what the message needs.
	toPath, err := domain.ParseHostPath(to)
	assert.NilError(t, err)
	e.runtime.SetStoragePlan(app.StorageMovePlan{}, &domain.StorageMoveError{
		Reason: domain.StorageMoveNoSpace, Target: toPath, Needed: 3 << 30, Free: 512 << 20,
	})
	_, err = e.client.PlanStorageMove(ctx, &cagov1.PlanStorageMoveRequest{Dir: to})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "storage-no-space")
	assert.Equal(t, info.GetMetadata()["target"], to)
	assert.Equal(t, info.GetMetadata()["needed"], "3.0 GiB")
	assert.Equal(t, info.GetMetadata()["free"], "512.0 MiB")
	assert.Equal(t, reason.Describe(i18n.New(i18n.Chinese), err, ""), "要复制约 3.0 GiB，但 "+to+" 所在的盘只剩 512.0 MiB 可用空间。")
}

// Moving the storage where it is, or inside it, is refused with the
// reason and what its message needs.
func TestMoveStorage_WhereItIsOrInside(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	got, err := e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	storage := got.GetStorageDir()
	inside := filepath.Join(storage, "lima", "x")

	_, err = e.client.MoveStorage(ctx, &cagov1.MoveStorageRequest{Dir: storage})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "storage-same")
	assert.Equal(t, info.GetMetadata()["storage"], storage)

	_, err = e.client.MoveStorage(ctx, &cagov1.MoveStorageRequest{Dir: inside})
	_, info = errorInfo(t, err)
	assert.Equal(t, info.GetReason(), "storage-inside")
	assert.Equal(t, info.GetMetadata()["target"], inside)
	assert.Equal(t, info.GetMetadata()["storage"], storage)
	assert.Equal(t, len(e.runtime.Moves()), 0)
}

// Saving a configuration that names an Identity there is not is refused at
// the field, as creating one is.
func TestApplyMachineConfig_UnknownIdentity(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	got, err := e.client.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: "work"})
	assert.NilError(t, err)

	_, err = e.client.ApplyMachineConfig(ctx, &cagov1.ApplyMachineConfigRequest{Yaml: got.GetYaml() + "identity: ghost\n"})

	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.NotFound)
	assert.Equal(t, info.GetReason(), "not-found")
	assert.Equal(t, info.GetMetadata()["identity"], "ghost")
	assert.Equal(t, info.GetMetadata()["field"], "identity")
}

func TestApplySettings_Errors(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	const head = "apiVersion: cago/v1\nkind: Settings\n"

	for _, tc := range []struct {
		name, yaml, reason string
		metadata           map[string]string
	}{
		{name: "syntax", yaml: head + "imageMirrors: [\n", reason: "config-syntax"},
		{name: "unknown field", yaml: head + "mirrors: []\n", reason: "config-syntax"},
		{name: "kind", yaml: "apiVersion: cago/v1\nkind: Machine\n", reason: "config-header"},
		{
			name: "mirror", yaml: head + "imageMirrors:\n  - https://ok.example/\n  - ftp://mirror.example/\n",
			reason: "image-mirror", metadata: map[string]string{"field": "imageMirrors[1]"},
		},
		{
			// Moving the storage takes MoveStorage, which moves what is there.
			name: "storage", yaml: head + "storage: D:/elsewhere\n",
			reason: "storage-change", metadata: map[string]string{"field": "storage"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.client.ApplySettings(ctx, &cagov1.ApplySettingsRequest{Yaml: tc.yaml})
			code, info := errorInfo(t, err)
			assert.Equal(t, code, codes.InvalidArgument)
			assert.Equal(t, info.GetReason(), tc.reason)
			for k, v := range tc.metadata {
				assert.Equal(t, info.GetMetadata()[k], v)
			}
		})
	}
	got, err := e.client.GetSettings(ctx, &cagov1.GetSettingsRequest{})
	assert.NilError(t, err)
	assert.Equal(t, got.GetYaml(), head, "nothing applied")
}

func TestExec_StreamsIOAndTheExitCode(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	e.runtime.SetExecHandler(func(command []string, stdio app.ExecIO) int {
		in, _ := io.ReadAll(stdio.Stdin)
		_, _ = stdio.Stdout.Write(bytes.ToUpper(in))
		_, _ = stdio.Stderr.Write([]byte("ran " + strings.Join(command, " ")))
		return 7
	})

	stream, err := e.client.Exec(ctx)
	assert.NilError(t, err)
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: &cagov1.ExecStart{
		Machine: "work", HostCwd: `C:\Users\me`, Command: []string{"tr", "a-z", "A-Z"},
	}}}))
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: []byte("hello")}}))
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_CloseStdin{CloseStdin: true}}))

	var stdout, stderr bytes.Buffer
	exit := int32(-1)
	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		assert.NilError(t, err)
		switch msg := resp.GetMsg().(type) {
		case *cagov1.ExecResponse_Stdout:
			stdout.Write(msg.Stdout)
		case *cagov1.ExecResponse_Stderr:
			stderr.Write(msg.Stderr)
		case *cagov1.ExecResponse_ExitCode:
			exit = msg.ExitCode
		}
	}
	assert.Equal(t, stdout.String(), "HELLO")
	assert.Equal(t, stderr.String(), "ran tr a-z A-Z")
	assert.Equal(t, exit, int32(7))
}

func TestExec_PassesTheTerminalAndItsResizes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	got := make(chan app.ExecIO, 1)
	e.runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		got <- stdio
		// The command reads no input: the resize must still arrive.
		size := <-stdio.Resize
		_, _ = fmt.Fprintf(stdio.Stdout, "%dx%d", size.Columns, size.Rows)
		return 0
	})

	stream, err := e.client.Exec(ctx)
	assert.NilError(t, err)
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: &cagov1.ExecStart{
		Machine: "work", Tty: true, Term: "screen", Size: &cagov1.TerminalSize{Columns: 100, Rows: 30},
	}}}))
	stdio := <-got
	assert.Assert(t, stdio.TTY)
	assert.Equal(t, stdio.Term, "screen")
	assert.Equal(t, stdio.Size, app.TerminalSize{Columns: 100, Rows: 30})
	for range 3 {
		assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: []byte("unread")}}))
	}
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Resize{Resize: &cagov1.TerminalSize{Columns: 120, Rows: 40}}}))

	var stdout bytes.Buffer
	for {
		resp, err := stream.Recv()
		assert.NilError(t, err)
		if out := resp.GetStdout(); out != nil {
			stdout.Write(out)
		}
		if _, ok := resp.GetMsg().(*cagov1.ExecResponse_ExitCode); ok {
			break
		}
	}
	assert.Equal(t, stdout.String(), "120x40")
}

func TestExec_OnlyTheLatestResizeWaits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work"})
	assert.NilError(t, err)
	e.runtime.SetExecHandler(func(_ []string, stdio app.ExecIO) int {
		// The end of input comes after the resizes: once it is in, so are
		// they, all sent while the command was yet to start.
		_, _ = io.ReadAll(stdio.Stdin)
		size := <-stdio.Resize
		_, _ = fmt.Fprintf(stdio.Stdout, "%dx%d", size.Columns, size.Rows)
		select {
		case s := <-stdio.Resize:
			_, _ = fmt.Fprintf(stdio.Stdout, " then %dx%d", s.Columns, s.Rows)
		default:
		}
		return 0
	})

	stream, err := e.client.Exec(ctx)
	assert.NilError(t, err)
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: &cagov1.ExecStart{Machine: "work", Tty: true}}}))
	for i := range uint32(5) {
		assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Resize{Resize: &cagov1.TerminalSize{Columns: 81 + i, Rows: 25}}}))
	}
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_CloseStdin{CloseStdin: true}}))

	var stdout bytes.Buffer
	for {
		resp, err := stream.Recv()
		assert.NilError(t, err)
		if out := resp.GetStdout(); out != nil {
			stdout.Write(out)
		}
		if _, ok := resp.GetMsg().(*cagov1.ExecResponse_ExitCode); ok {
			break
		}
	}
	assert.Equal(t, stdout.String(), "85x25")
}

func TestExec_ErrorsOfTheSession(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		err      error
		reason   string
		metadata map[string]string
	}{
		{
			&app.MachineUnreachableError{Machine: "work", Err: errors.New("connection refused")},
			"machine-unreachable",
			map[string]string{"machine": "work", "error": "connection refused"},
		},
		{
			&app.HostKeyMismatchError{Machine: "work", Got: "SHA256:abc", Pinned: "SHA256:def"},
			"host-key-mismatch",
			map[string]string{"machine": "work", "presented": "SHA256:abc", "pinned": "SHA256:def"},
		},
		{&app.SessionLostError{Machine: "work"}, "session-lost", map[string]string{"machine": "work"}},
	} {
		e := newEnv(t)
		_, err := e.client.CreateMachine(t.Context(), &cagov1.CreateMachineRequest{Name: "work"})
		assert.NilError(t, err)
		e.runtime.FailExec(fmt.Errorf("exec: %w", tc.err))
		stream, err := e.client.Exec(t.Context())
		assert.NilError(t, err)
		assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Start{Start: &cagov1.ExecStart{Machine: "work"}}}))
		_, err = stream.Recv()
		_, info := errorInfo(t, err)
		assert.Equal(t, info.GetReason(), tc.reason)
		assert.DeepEqual(t, info.GetMetadata(), tc.metadata)
	}
}

func TestExec_FirstMessageMustBeStart(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stream, err := e.client.Exec(t.Context())
	assert.NilError(t, err)
	assert.NilError(t, stream.Send(&cagov1.ExecRequest{Msg: &cagov1.ExecRequest_Stdin{Stdin: []byte("x")}}))
	_, err = stream.Recv()
	assert.Equal(t, status.Code(err), codes.InvalidArgument)
}

func TestSecretsAndIdentities(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	_, err := e.client.CreateIdentity(ctx, &cagov1.CreateIdentityRequest{Name: "team"})
	assert.NilError(t, err)
	_, err = e.client.ApplyIdentityConfig(ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: "apiVersion: cago/v1\nkind: Identity\nname: team\ndescription: 公司账号\n" +
		"mounts:\n  - host: C:/Users/me/.claude\n    target: ~/.claude\n    writable: true\n"})
	assert.NilError(t, err)
	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: "team"}},
		Name:  "ANTHROPIC_API_KEY", Value: "sk-secret-value",
	})
	assert.NilError(t, err)
	assert.Equal(t, e.secrets.All()["identity/team/ANTHROPIC_API_KEY"], "sk-secret-value")

	ids, err := e.client.ListIdentities(ctx, &cagov1.ListIdentitiesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(ids.GetIdentities()), 1)
	assert.Equal(t, ids.GetIdentities()[0].GetDescription(), "公司账号")
	assert.DeepEqual(t, ids.GetIdentities()[0].GetSecrets(), []string{"ANTHROPIC_API_KEY"})
	assert.Equal(t, ids.GetIdentities()[0].GetMounts(), int32(1))

	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{
		Scope: &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: "ghost"}},
		Name:  "TOKEN", Value: "sk-should-not-leak",
	})
	assert.Equal(t, status.Code(err), codes.NotFound)
	assert.Assert(t, !strings.Contains(err.Error(), "sk-should-not-leak"))

	_, err = e.client.SetSecret(ctx, &cagov1.SetSecretRequest{Name: "TOKEN", Value: "x"})
	assert.Equal(t, status.Code(err), codes.InvalidArgument, "a scope is required")
}

func TestCatalogs(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tpls, err := e.client.ListTemplates(t.Context(), &cagov1.ListTemplatesRequest{})
	assert.NilError(t, err)
	assert.Equal(t, tpls.GetTemplates()[0].GetName(), "claude-code-dev")
	assert.Assert(t, tpls.GetTemplates()[0].GetBuiltIn())
	assert.DeepEqual(t, tpls.GetTemplates()[0].GetTools(), []string{"claude-code"})

	tools, err := e.client.ListTools(t.Context(), &cagov1.ListToolsRequest{})
	assert.NilError(t, err)
	byName := map[string]*cagov1.ToolSummary{}
	for _, s := range tools.GetTools() {
		byName[s.GetName()] = s
	}
	claude := byName["claude-code"]
	assert.Assert(t, claude.GetBuiltIn() && !claude.GetDefault() && claude.GetUpdatable())
	assert.DeepEqual(t, claude.GetRequires(), []string{"node"})
	assert.DeepEqual(t, byName["node"].GetVersions(), []string{"24", "22"})
	assert.Assert(t, byName["node"].GetDefault())
	assert.Assert(t, byName["cjk-fonts"].GetDefault())

	// Descriptions come in both languages, whatever the client's.
	assert.Equal(t, tpls.GetTemplates()[0].GetDescription(), "Claude Code development")
	assert.Equal(t, tpls.GetTemplates()[0].GetDescriptionZh(), "Claude Code 开发环境")
	assert.Equal(t, byName["cjk-fonts"].GetDescription(), "CJK fonts")
	assert.Equal(t, byName["cjk-fonts"].GetDescriptionZh(), "中日韩字体")

	// The Golden Image holds the built-in default Tools.
	var preinstalled []string
	for _, s := range tools.GetTools() {
		if s.GetPreinstalled() {
			preinstalled = append(preinstalled, s.GetName())
		}
	}
	assert.DeepEqual(t, preinstalled, []string{"cjk-fonts", "git", "node"})
}

func TestGetTemplateConfig(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()

	// A built-in Template, as its file has it: what it does not set stays out.
	builtIn, err := e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "claude-code-dev"})
	assert.NilError(t, err)
	assert.Assert(t, builtIn.GetBuiltIn())
	assert.Equal(t, builtIn.GetYaml(), apptest.TemplateYAML)

	// A user's Template, as written, comments and all.
	offline := "apiVersion: cago/v1\nkind: Template\nname: offline\n# no network\negress:\n  mode: offline\n"
	writeTemplate(t, e, "offline", offline)
	user, err := e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "offline"})
	assert.NilError(t, err)
	assert.Assert(t, !user.GetBuiltIn())
	assert.Equal(t, user.GetYaml(), offline)

	// A user's Template replaces the built-in one of the same name, as in ListTemplates.
	mine := "apiVersion: cago/v1\nkind: Template\nname: claude-code-dev\ndescription: mine\ntools: [codex]\n"
	writeTemplate(t, e, "claude-code-dev", mine)
	replaced, err := e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "claude-code-dev"})
	assert.NilError(t, err)
	assert.Assert(t, !replaced.GetBuiltIn())
	assert.Equal(t, replaced.GetYaml(), mine)

	_, err = e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "ghost"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.NotFound)
	assert.Equal(t, info.GetReason(), "not-found")

	_, err = e.client.GetTemplateConfig(ctx, &cagov1.GetTemplateConfigRequest{Name: "Not A Name"})
	assert.Equal(t, status.Code(err), codes.InvalidArgument)
}

// writeTemplate writes a user Template's file as given.
func writeTemplate(t *testing.T, e env, name, text string) {
	t.Helper()
	dir := filepath.Join(e.store.ConfigDir().String(), "templates")
	assert.NilError(t, os.MkdirAll(dir, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(text), 0o600))
}

func TestGetMachineTools(t *testing.T) {
	t.Parallel()
	e := newEnv(t) // the host's language is Chinese
	ctx := t.Context()
	_, err := e.client.CreateMachine(ctx, &cagov1.CreateMachineRequest{Name: "work", Template: "claude-code-dev"})
	assert.NilError(t, err)

	resp, err := e.client.GetMachineTools(ctx, &cagov1.GetMachineToolsRequest{Name: "work"})
	assert.NilError(t, err)
	var got []string
	for _, tool := range resp.GetTools() {
		got = append(got, fmt.Sprint(tool.GetName(), "@", tool.GetVersion(), " ", tool.GetSources()))
	}
	assert.DeepEqual(t, got, []string{
		"cjk-fonts@ [TOOL_SOURCE_DEFAULT TOOL_SOURCE_LOCALE]",
		"git@ [TOOL_SOURCE_DEFAULT]",
		"node@24 [TOOL_SOURCE_DEFAULT TOOL_SOURCE_DEPENDENCY]",
		"claude-code@ [TOOL_SOURCE_SELECTED]",
	})

	// A selected Tool that is no longer defined.
	name, err := domain.ParseMachineName("work")
	assert.NilError(t, err)
	deno, err := domain.ParseToolName("deno")
	assert.NilError(t, err)
	m, err := e.store.LoadMachine(name)
	assert.NilError(t, err)
	m.Tools = []domain.ToolSelection{{Name: deno}}
	_, err = e.store.SaveMachine(m, nil)
	assert.NilError(t, err)
	_, err = e.client.GetMachineTools(ctx, &cagov1.GetMachineToolsRequest{Name: "work"})
	code, info := errorInfo(t, err)
	assert.Equal(t, code, codes.InvalidArgument)
	assert.Equal(t, info.GetReason(), "unknown-tool")
	assert.Equal(t, info.GetMetadata()["tool"], "deno")

	_, err = e.client.GetMachineTools(ctx, &cagov1.GetMachineToolsRequest{Name: "ghost"})
	assert.Equal(t, status.Code(err), codes.NotFound)
}
