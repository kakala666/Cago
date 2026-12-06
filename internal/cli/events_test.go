// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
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
