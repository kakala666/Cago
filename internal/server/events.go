// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
)

// WatchEvents streams Machine events until the caller goes away. The headers
// go out once the subscription is in place.
func (s *Server) WatchEvents(req *cagov1.WatchEventsRequest, stream grpc.ServerStreamingServer[cagov1.WatchEventsResponse]) error {
	sub, err := s.svc.Subscribe(req.GetMachine())
	if err != nil {
		return toStatus(err)
	}
	defer sub.Close()
	if err := stream.SendHeader(metadata.MD{}); err != nil {
		return err
	}
	ctx := stream.Context()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			return ctx.Err()
		}
		if err := stream.Send(toEvent(ev)); err != nil {
			return err
		}
	}
}

func toEvent(ev app.Event) *cagov1.WatchEventsResponse {
	return &cagov1.WatchEventsResponse{
		Machine: ev.Machine,
		Dropped: uint32(ev.Dropped), //nolint:gosec // bounded by the events published
		Event: &cagov1.WatchEventsResponse_MachineState{MachineState: &cagov1.MachineStateChanged{
			State: toStateEnum(ev.State), Error: ev.Error,
		}},
	}
}

func toStateEnum(s app.MachineState) cagov1.MachineState {
	switch s {
	case app.MachineCreated:
		return cagov1.MachineState_MACHINE_STATE_CREATED
	case app.MachineStarting:
		return cagov1.MachineState_MACHINE_STATE_STARTING
	case app.MachineRunning:
		return cagov1.MachineState_MACHINE_STATE_RUNNING
	case app.MachineStopping:
		return cagov1.MachineState_MACHINE_STATE_STOPPING
	case app.MachineStopped:
		return cagov1.MachineState_MACHINE_STATE_STOPPED
	case app.MachineDeleted:
		return cagov1.MachineState_MACHINE_STATE_DELETED
	case app.MachineBroken:
		return cagov1.MachineState_MACHINE_STATE_BROKEN
	default:
		return cagov1.MachineState_MACHINE_STATE_UNSPECIFIED
	}
}
