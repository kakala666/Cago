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
		resp := toEvent(ev)
		if resp == nil {
			continue
		}
		if err := stream.Send(resp); err != nil {
			return err
		}
	}
}

// toEvent is ev as the API sends it; nil for an event of no kind known here.
func toEvent(ev app.Event) *cagov1.WatchEventsResponse {
	resp := &cagov1.WatchEventsResponse{
		Machine: ev.Machine,
		Dropped: uint32(ev.Dropped), //nolint:gosec // bounded by the events published
	}
	switch {
	case ev.Progress != nil:
		p := ev.Progress
		resp.Event = &cagov1.WatchEventsResponse_StartProgress{StartProgress: &cagov1.StartProgress{
			Stage: toStageEnum(p.Stage), Done: p.Done, Total: p.Total,
		}}
		return resp
	case ev.Port != nil:
		resp.Event = &cagov1.WatchEventsResponse_PortChanged{PortChanged: &cagov1.PortChanged{
			Port: toPortStatus(ev.Port.Port), Removed: ev.Port.Removed,
		}}
		return resp
	case ev.Sync != nil:
		resp.Event = &cagov1.WatchEventsResponse_MountSync{MountSync: toMountSync(*ev.Sync)}
		return resp
	case ev.Config != nil:
		resp.Event = &cagov1.WatchEventsResponse_ConfigChanged{ConfigChanged: &cagov1.ConfigChanged{Version: ev.Config.Version}}
		return resp
	case ev.Snapshot != nil:
		resp.Event = &cagov1.WatchEventsResponse_SnapshotChanged{SnapshotChanged: &cagov1.SnapshotChanged{
			Snapshot: ev.Snapshot.Name, Change: toChangeEnum(ev.Snapshot.Change),
		}}
		return resp
	case ev.Identity != nil:
		resp.Event = &cagov1.WatchEventsResponse_IdentityChanged{IdentityChanged: &cagov1.IdentityChanged{
			Identity: ev.Identity.Name, Change: toChangeEnum(ev.Identity.Change), Version: ev.Identity.Version,
		}}
		return resp
	case ev.State != "":
		st := &cagov1.MachineStateChanged{State: toStateEnum(ev.State), Error: ev.Error}
		if ev.Cause != nil {
			c := describe(ev.Cause)
			st.Reason, st.Metadata = c.reason, c.metadata
		}
		resp.Event = &cagov1.WatchEventsResponse_MachineState{MachineState: st}
		return resp
	default:
		return nil
	}
}

func toChangeEnum(c app.Change) cagov1.Change {
	switch c {
	case app.ChangeCreated:
		return cagov1.Change_CHANGE_CREATED
	case app.ChangeModified:
		return cagov1.Change_CHANGE_MODIFIED
	case app.ChangeDeleted:
		return cagov1.Change_CHANGE_DELETED
	case app.ChangeRestored:
		return cagov1.Change_CHANGE_RESTORED
	default:
		return cagov1.Change_CHANGE_UNSPECIFIED
	}
}

func toStageEnum(s app.StartStage) cagov1.StartStage {
	switch s {
	case app.StageDownloadingImage:
		return cagov1.StartStage_START_STAGE_DOWNLOADING_IMAGE
	case app.StageBooting:
		return cagov1.StartStage_START_STAGE_BOOTING
	case app.StageProvisioning:
		return cagov1.StartStage_START_STAGE_PROVISIONING
	case app.StageSyncing:
		return cagov1.StartStage_START_STAGE_SYNCING
	default:
		return cagov1.StartStage_START_STAGE_UNSPECIFIED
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
