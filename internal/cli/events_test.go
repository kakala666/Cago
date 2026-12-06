// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/i18n"
)

func TestStartAndStop_ShowTheStateChanges(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)

	res := r.run(t, "", i18n.English, "start", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "work: starting\nwork: running\nStarted machine work.\n")

	res = r.run(t, "", i18n.Chinese, "stop", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "work：停止中\nwork：已停止\n已停止机器 work。\n")
}

func TestStart_ARefusedReadOnlyMountSaysWhyAndHowToFixIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.runtime.FailStart(&app.ReadOnlyMountError{Machine: "work", Target: "/work/docs"})

	res := r.run(t, "", i18n.English, "start", "work")
	assert.Assert(t, res.code != 0)
	assert.Assert(t, strings.Contains(res.stderr,
		"Mount /work/docs of machine work is read-only, but this host shares Mounts over virtiofs, whose virtiofsd can share a directory only writable, "+
			"so Cago does not start the machine. Make the Mount writable (writable: true), "+
			"or synced (sync: true) to give the machine a copy that follows the host's files: cago edit work"), res.stderr)

	res = r.run(t, "", i18n.Chinese, "start", "work")
	assert.Assert(t, res.code != 0)
	assert.Assert(t, strings.Contains(res.stderr,
		"机器 work 的挂载 /work/docs 是只读的，但这台宿主机通过 virtiofs 共享挂载，而 virtiofsd 只能以可写方式共享目录，因此 Cago 不启动这台机器。"+
			"请把挂载改为可写（writable: true），或者改为同步（sync: true），让机器里保存一份跟随宿主文件变化的副本：cago edit work"), res.stderr)
}

const mib = 1 << 20

// firstStart is what a first start reports: the image download, then the
// Machine's boot, its Provision Scripts and the first sync.
var firstStart = []app.StartProgress{
	{Stage: app.StageDownloadingImage, Done: 0, Total: 300 * mib},
	{Stage: app.StageDownloadingImage, Done: 150 * mib, Total: 300 * mib},
	{Stage: app.StageBooting},
	{Stage: app.StageProvisioning},
	{Stage: app.StageSyncing, Done: 2, Total: 5},
}

func TestStart_ShowsTheKeyStepsWhenNotOnATerminal(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.runtime.ReportOnStart(firstStart...)

	res := r.run(t, "", i18n.English, "start", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "work: starting\n"+
		"work: downloading the image\n"+
		"work: booting\n"+
		"work: running the init scripts\n"+
		"work: syncing for the first time\n"+
		"work: running\n"+
		"Started machine work.\n")
}

func TestStart_DrawsTheProgressInPlaceOnATerminal(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.Chinese, "create", "work").code, 0)
	r.runtime.ReportOnStart(firstStart...)
	r.tty = true

	res := r.run(t, "", i18n.Chinese, "start", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "work：启动中\n"+
		"\r\x1b[Kwork：下载镜像 0 B / 300.0 MiB（0%）"+
		"\r\x1b[Kwork：下载镜像 150.0 MiB / 300.0 MiB（50%）\n"+
		"\r\x1b[Kwork：开机\n"+
		"\r\x1b[Kwork：执行初始化脚本\n"+
		"\r\x1b[Kwork：首次同步 2/5 个文件\n"+
		"work：运行中\n"+
		"已启动机器 work。\n")
}

func TestStart_StopsAtTheFailedStep(t *testing.T) {
	t.Parallel()
	for _, tty := range []bool{false, true} {
		t.Run(fmt.Sprintf("tty=%v", tty), func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
			r.runtime.ReportOnStart(firstStart[2:4]...)
			r.runtime.FailStart(errors.New("the boot scripts did not finish"))
			r.tty = tty

			res := r.run(t, "", i18n.English, "start", "work")
			assert.Equal(t, res.code, 1)
			want := "work: starting\nwork: booting\nwork: running the init scripts\nwork: running the init scripts failed\n"
			if tty {
				want = "work: starting\n\r\x1b[Kwork: booting\n\r\x1b[Kwork: running the init scripts\nwork: running the init scripts failed\n"
			}
			assert.Equal(t, res.stdout, want)
			assert.Assert(t, strings.Contains(res.stderr, "the boot scripts did not finish"), res.stderr)
		})
	}
}

// noEvents is a client of a cagod without WatchEvents (an older one).
type noEvents struct{ cagov1.CagoServiceClient }

func (noEvents) WatchEvents(context.Context, *cagov1.WatchEventsRequest, ...grpc.CallOption) (grpc.ServerStreamingClient[cagov1.WatchEventsResponse], error) {
	return nil, status.Error(codes.Unimplemented, "unknown method WatchEvents")
}

func TestStart_WorksWithoutEvents(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	assert.Equal(t, r.run(t, "", i18n.English, "create", "work").code, 0)
	r.client = noEvents{r.client}

	res := r.run(t, "", i18n.English, "start", "work")
	assert.Equal(t, res.code, 0, res.stderr)
	assert.Equal(t, res.stdout, "Started machine work.\n")
}
