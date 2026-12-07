// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package server implements the cago.v1 gRPC API on top of the app's use
// cases. It is a thin translation layer: no business rules live here.
package server

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/controlchar"
	"github.com/kakala666/cago/internal/domain"
)

// Versions reported by GetVersion.
type Versions struct {
	Cago string
	Lima string
}

// Server implements cagov1.CagoServiceServer.
type Server struct {
	cagov1.UnimplementedCagoServiceServer
	svc      *app.Service
	versions Versions
}

// New returns a Server for svc.
func New(svc *app.Service, versions Versions) *Server {
	return &Server{svc: svc, versions: versions}
}

// GetVersion reports the Cago and Lima versions, and the host's locale.
func (s *Server) GetVersion(context.Context, *cagov1.GetVersionRequest) (*cagov1.GetVersionResponse, error) {
	locale := s.svc.HostLocale()
	return &cagov1.GetVersionResponse{
		Cago: s.versions.Cago, Lima: s.versions.Lima,
		HostLanguage: locale.Language.String(), HostTimezone: locale.Timezone.String(),
	}, nil
}

// CheckHost runs the Host Checks.
func (s *Server) CheckHost(ctx context.Context, _ *cagov1.CheckHostRequest) (*cagov1.CheckHostResponse, error) {
	resp := &cagov1.CheckHostResponse{}
	for _, c := range s.svc.CheckHost(ctx) {
		check := &cagov1.HostCheck{Name: c.Name, Status: toHostCheckStatus(c.Status), Reason: string(c.Reason), Details: c.Details}
		for _, f := range c.Fix {
			check.Fix = append(check.Fix, &cagov1.HostFix{Label: f.Label, Command: f.Command})
		}
		resp.Checks = append(resp.Checks, check)
	}
	return resp, nil
}

func toHostCheckStatus(s domain.HostCheckStatus) cagov1.HostCheckStatus {
	switch s {
	case domain.HostCheckPassed:
		return cagov1.HostCheckStatus_HOST_CHECK_STATUS_PASS
	case domain.HostCheckWarning:
		return cagov1.HostCheckStatus_HOST_CHECK_STATUS_WARN
	case domain.HostCheckFailed:
		return cagov1.HostCheckStatus_HOST_CHECK_STATUS_FAIL
	default:
		return cagov1.HostCheckStatus_HOST_CHECK_STATUS_UNSPECIFIED
	}
}

// ListMachines lists Machines with their status.
func (s *Server) ListMachines(ctx context.Context, _ *cagov1.ListMachinesRequest) (*cagov1.ListMachinesResponse, error) {
	list, problems, err := s.svc.ListMachines(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.ListMachinesResponse{Problems: toProblems(problems)}
	for _, m := range list {
		resp.Machines = append(resp.Machines, toMachineSummary(m))
	}
	return resp, nil
}

// CreateMachine stores a new Machine configuration: the whole one given as
// YAML, or one made from a name, a Template and an Identity.
func (s *Server) CreateMachine(ctx context.Context, req *cagov1.CreateMachineRequest) (*cagov1.CreateMachineResponse, error) {
	m, text, err := s.newMachine(ctx, req)
	if err != nil {
		return nil, toStatus(err)
	}
	version, err := s.svc.CreateMachineFrom(ctx, m, text)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.CreateMachineResponse{
		Machine: toMachineSummary(app.MachineSummary{Machine: m, Status: app.StatusNotCreated}),
		Version: version,
	}, nil
}

// newMachine is the Machine req describes and its file as written: the
// YAML given, or the file of the Template it is made from (nil for none).
func (s *Server) newMachine(ctx context.Context, req *cagov1.CreateMachineRequest) (domain.Machine, []byte, error) {
	if req.GetYaml() == "" {
		return s.svc.NewMachine(ctx, app.CreateMachineRequest{
			Name: req.GetName(), DisplayName: req.GetDisplayName(), Template: req.GetTemplate(), Identity: req.GetIdentity(),
		})
	}
	for _, f := range []struct{ field, value string }{
		{"name", req.GetName()},
		{"displayName", req.GetDisplayName()},
		{"template", req.GetTemplate()},
		{"identity", req.GetIdentity()},
	} {
		if f.value != "" {
			return domain.Machine{}, nil, &config.FieldError{Field: f.field, Err: errYAMLExclusive}
		}
	}
	text := []byte(req.GetYaml())
	m, err := config.ParseMachine(text)
	return m, text, err
}

// StartMachine starts a Machine.
func (s *Server) StartMachine(ctx context.Context, req *cagov1.StartMachineRequest) (*cagov1.StartMachineResponse, error) {
	return &cagov1.StartMachineResponse{}, toStatus(s.svc.StartMachine(ctx, req.GetName()))
}

// StopMachine stops a Machine.
func (s *Server) StopMachine(ctx context.Context, req *cagov1.StopMachineRequest) (*cagov1.StopMachineResponse, error) {
	return &cagov1.StopMachineResponse{}, toStatus(s.svc.StopMachine(ctx, req.GetName()))
}

// DeleteMachine deletes a Machine.
func (s *Server) DeleteMachine(ctx context.Context, req *cagov1.DeleteMachineRequest) (*cagov1.DeleteMachineResponse, error) {
	return &cagov1.DeleteMachineResponse{}, toStatus(s.svc.DeleteMachine(ctx, req.GetName()))
}

// GetMachineConfig returns a Machine's machine.yaml, as written.
func (s *Server) GetMachineConfig(ctx context.Context, req *cagov1.GetMachineConfigRequest) (*cagov1.GetMachineConfigResponse, error) {
	data, version, err := s.svc.MachineFile(ctx, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.GetMachineConfigResponse{Yaml: string(data), Version: version}, nil
}

// GetMachineTools lists the Tools a Machine gets when it next starts.
func (s *Server) GetMachineTools(ctx context.Context, req *cagov1.GetMachineToolsRequest) (*cagov1.GetMachineToolsResponse, error) {
	tools, err := s.svc.MachineTools(ctx, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.GetMachineToolsResponse{}
	for _, r := range tools {
		tool := &cagov1.InstalledTool{Name: r.Definition.Name.String(), Version: r.Version}
		for _, src := range r.Sources {
			tool.Sources = append(tool.Sources, toolSources[src])
		}
		resp.Tools = append(resp.Tools, tool)
	}
	return resp, nil
}

var toolSources = map[domain.ToolSource]cagov1.ToolSource{
	domain.ToolSelected:   cagov1.ToolSource_TOOL_SOURCE_SELECTED,
	domain.ToolDefault:    cagov1.ToolSource_TOOL_SOURCE_DEFAULT,
	domain.ToolDependency: cagov1.ToolSource_TOOL_SOURCE_DEPENDENCY,
	domain.ToolLocale:     cagov1.ToolSource_TOOL_SOURCE_LOCALE,
}

// ApplyMachineConfig replaces the configuration of the Machine the document
// names, if it is still at the version the caller read. The document is
// stored as written.
func (s *Server) ApplyMachineConfig(ctx context.Context, req *cagov1.ApplyMachineConfigRequest) (*cagov1.ApplyMachineConfigResponse, error) {
	text := []byte(req.GetYaml())
	m, err := config.ParseMachine(text)
	if err != nil {
		return nil, toStatus(err)
	}
	version, err := s.svc.ReplaceMachine(ctx, m, text, req.GetVersion())
	if left, ok := errors.AsType[*app.ProxyPasswordLeftError](err); ok {
		// Saved all the same.
		return &cagov1.ApplyMachineConfigResponse{Version: version, ProxyPasswordLeft: toProblem(left)}, nil
	}
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.ApplyMachineConfigResponse{Version: version}, nil
}

// ListSnapshots lists a Machine's Snapshots.
func (s *Server) ListSnapshots(ctx context.Context, req *cagov1.ListSnapshotsRequest) (*cagov1.ListSnapshotsResponse, error) {
	snaps, err := s.svc.ListSnapshots(ctx, req.GetMachine())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.ListSnapshotsResponse{}
	for _, sn := range snaps {
		resp.Snapshots = append(resp.Snapshots, toSnapshot(sn))
	}
	return resp, nil
}

func toSnapshot(sn domain.Snapshot) *cagov1.Snapshot {
	var created int64
	if !sn.Created.IsZero() {
		created = sn.Created.Unix()
	}
	return &cagov1.Snapshot{Name: sn.Name.String(), CreatedUnix: created, Note: controlchar.ToSpaces(sn.Note)}
}

// CreateSnapshot saves a stopped Machine's disk, with a note.
func (s *Server) CreateSnapshot(ctx context.Context, req *cagov1.CreateSnapshotRequest) (*cagov1.CreateSnapshotResponse, error) {
	taken, err := s.svc.CreateSnapshot(ctx, req.GetMachine(), req.GetSnapshot(), req.GetNote())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.CreateSnapshotResponse{Snapshot: toSnapshot(taken)}, nil
}

// RestoreSnapshot rolls a stopped Machine back to a Snapshot.
func (s *Server) RestoreSnapshot(ctx context.Context, req *cagov1.RestoreSnapshotRequest) (*cagov1.RestoreSnapshotResponse, error) {
	return &cagov1.RestoreSnapshotResponse{}, toStatus(s.svc.RestoreSnapshot(ctx, req.GetMachine(), req.GetSnapshot()))
}

// DeleteSnapshot removes a Snapshot.
func (s *Server) DeleteSnapshot(ctx context.Context, req *cagov1.DeleteSnapshotRequest) (*cagov1.DeleteSnapshotResponse, error) {
	return &cagov1.DeleteSnapshotResponse{}, toStatus(s.svc.DeleteSnapshot(ctx, req.GetMachine(), req.GetSnapshot()))
}

// ListIdentities lists Identities.
func (s *Server) ListIdentities(ctx context.Context, _ *cagov1.ListIdentitiesRequest) (*cagov1.ListIdentitiesResponse, error) {
	ids, problems := s.svc.ListIdentities(ctx)
	resp := &cagov1.ListIdentitiesResponse{Problems: toProblems(problems)}
	for _, id := range ids {
		resp.Identities = append(resp.Identities, &cagov1.IdentitySummary{
			Name: id.Name.String(), Description: controlchar.ToSpaces(id.Description), Secrets: id.Layer.Secrets, Mounts: int32(len(id.Layer.Mounts)), //nolint:gosec // small counts
		})
	}
	return resp, nil
}

// CreateIdentity stores a new Identity: the whole one given as YAML, or an
// empty one of a name.
func (s *Server) CreateIdentity(ctx context.Context, req *cagov1.CreateIdentityRequest) (*cagov1.CreateIdentityResponse, error) {
	id, text, err := newIdentity(req)
	if err != nil {
		return nil, toStatus(err)
	}
	version, err := s.svc.CreateIdentityFrom(ctx, id, text)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.CreateIdentityResponse{Version: version}, nil
}

// newIdentity is the Identity req describes and its file as written: the
// YAML given, nil for an empty one of a name.
func newIdentity(req *cagov1.CreateIdentityRequest) (domain.Identity, []byte, error) {
	if req.GetYaml() == "" {
		name, err := domain.ParseIdentityName(req.GetName())
		return domain.Identity{Name: name}, nil, err
	}
	if req.GetName() != "" {
		return domain.Identity{}, nil, &config.FieldError{Field: "name", Err: errYAMLExclusive}
	}
	text := []byte(req.GetYaml())
	id, err := config.ParseIdentity(text)
	return id, text, err
}

// DeleteIdentity deletes an unused Identity.
func (s *Server) DeleteIdentity(ctx context.Context, req *cagov1.DeleteIdentityRequest) (*cagov1.DeleteIdentityResponse, error) {
	return &cagov1.DeleteIdentityResponse{}, toStatus(s.svc.DeleteIdentity(ctx, req.GetName()))
}

// GetIdentityConfig returns an Identity's identity.yaml, as written.
func (s *Server) GetIdentityConfig(ctx context.Context, req *cagov1.GetIdentityConfigRequest) (*cagov1.GetIdentityConfigResponse, error) {
	data, version, err := s.svc.IdentityFile(ctx, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.GetIdentityConfigResponse{Yaml: string(data), Version: version}, nil
}

// ApplyIdentityConfig replaces the configuration of the Identity the
// document names, if it is still at the version the caller read. The
// document is stored as written.
func (s *Server) ApplyIdentityConfig(ctx context.Context, req *cagov1.ApplyIdentityConfigRequest) (*cagov1.ApplyIdentityConfigResponse, error) {
	text := []byte(req.GetYaml())
	id, err := config.ParseIdentity(text)
	if err != nil {
		return nil, toStatus(err)
	}
	version, err := s.svc.ReplaceIdentity(ctx, id, text, req.GetVersion())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.ApplyIdentityConfigResponse{Version: version}, nil
}

// ListPorts lists a running Machine's Port Forwards as they are.
func (s *Server) ListPorts(ctx context.Context, req *cagov1.ListPortsRequest) (*cagov1.ListPortsResponse, error) {
	ports, err := s.svc.MachinePorts(ctx, req.GetMachine())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.ListPortsResponse{}
	for _, p := range ports {
		resp.Ports = append(resp.Ports, toPortStatus(p))
	}
	return resp, nil
}

func toPortStatus(p app.PortStatus) *cagov1.PortStatus {
	return &cagov1.PortStatus{Protocol: p.Protocol, GuestAddress: p.Guest, HostAddress: p.Host, Error: p.Error}
}

// MoveStorage moves the images and the Machines' disks to another directory.
func (s *Server) MoveStorage(ctx context.Context, req *cagov1.MoveStorageRequest) (*cagov1.MoveStorageResponse, error) {
	return &cagov1.MoveStorageResponse{}, toStatus(s.svc.MoveStorage(ctx, req.GetDir()))
}

// GetSettings returns settings.yaml, as written, and the storage directory.
func (s *Server) GetSettings(ctx context.Context, _ *cagov1.GetSettingsRequest) (*cagov1.GetSettingsResponse, error) {
	data, storage, version, err := s.svc.SettingsFile(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.GetSettingsResponse{Yaml: string(data), StorageDir: storage.String(), Version: version}, nil
}

// ApplySettings replaces settings.yaml, but for the storage, if it is still
// at the version the caller read. The document is stored as written.
func (s *Server) ApplySettings(ctx context.Context, req *cagov1.ApplySettingsRequest) (*cagov1.ApplySettingsResponse, error) {
	text := []byte(req.GetYaml())
	settings, err := config.ParseSettings(text)
	if err != nil {
		return nil, toStatus(err)
	}
	version, err := s.svc.ReplaceSettings(ctx, settings, text, req.GetVersion())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.ApplySettingsResponse{Version: version}, nil
}

// GetMountSync reports the sync of a running Machine's synced Mounts.
func (s *Server) GetMountSync(ctx context.Context, req *cagov1.GetMountSyncRequest) (*cagov1.GetMountSyncResponse, error) {
	mounts, err := s.svc.MachineSync(ctx, req.GetMachine())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.GetMountSyncResponse{}
	for _, m := range mounts {
		resp.Mounts = append(resp.Mounts, toMountSync(m))
	}
	return resp, nil
}

func toMountSync(m app.MountSyncStatus) *cagov1.MountSync {
	return &cagov1.MountSync{
		Target: m.Target, State: m.State, Progress: m.Progress,
		Conflicts: m.Conflicts, Problems: m.Problems, Error: m.Error,
	}
}

// SetSecret stores a Secret value in the host credential store.
func (s *Server) SetSecret(ctx context.Context, req *cagov1.SetSecretRequest) (*cagov1.SetSecretResponse, error) {
	if machine, ok := req.GetScope().GetOwner().(*cagov1.SecretScope_Proxy); ok {
		return &cagov1.SetSecretResponse{}, toStatus(s.svc.SetProxyPassword(ctx, machine.Proxy, req.GetValue()))
	}
	scope, err := toScope(req.GetScope())
	if err != nil {
		return nil, err
	}
	list, err := s.svc.SetSecret(ctx, scope, req.GetName(), req.GetValue())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.SetSecretResponse{Secrets: list.Names, Version: list.Version}, nil
}

// DeleteSecret removes a Secret.
func (s *Server) DeleteSecret(ctx context.Context, req *cagov1.DeleteSecretRequest) (*cagov1.DeleteSecretResponse, error) {
	if machine, ok := req.GetScope().GetOwner().(*cagov1.SecretScope_Proxy); ok {
		return &cagov1.DeleteSecretResponse{}, toStatus(s.svc.DeleteProxyPassword(ctx, machine.Proxy))
	}
	scope, err := toScope(req.GetScope())
	if err != nil {
		return nil, err
	}
	list, err := s.svc.DeleteSecret(ctx, scope, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.DeleteSecretResponse{Secrets: list.Names, Version: list.Version}, nil
}

// GetSecretStatus reports which Secrets have a value, never the values.
func (s *Server) GetSecretStatus(ctx context.Context, req *cagov1.GetSecretStatusRequest) (*cagov1.GetSecretStatusResponse, error) {
	if machine, ok := req.GetScope().GetOwner().(*cagov1.SecretScope_Proxy); ok {
		set, err := s.svc.ProxyPasswordSet(ctx, machine.Proxy)
		if err != nil {
			return nil, toStatus(err)
		}
		return &cagov1.GetSecretStatusResponse{Secrets: []*cagov1.SecretStatus{{Name: domain.ProxyPasswordName, Set: set}}}, nil
	}
	scope, err := toScope(req.GetScope())
	if err != nil {
		return nil, err
	}
	states, err := s.svc.SecretStatus(ctx, scope, req.GetNames())
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.GetSecretStatusResponse{}
	for _, st := range states {
		resp.Secrets = append(resp.Secrets, &cagov1.SecretStatus{Name: st.Name, Set: st.Set})
	}
	return resp, nil
}

// ListTemplates lists built-in and user Templates.
func (s *Server) ListTemplates(ctx context.Context, _ *cagov1.ListTemplatesRequest) (*cagov1.ListTemplatesResponse, error) {
	list, problems, err := s.svc.ListTemplates(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.ListTemplatesResponse{Problems: toProblems(problems)}
	for _, t := range list {
		summary := &cagov1.TemplateSummary{
			Name: t.Template.Name.String(), BuiltIn: t.BuiltIn,
			Description: controlchar.ToSpaces(t.Template.Description.English), DescriptionZh: controlchar.ToSpaces(t.Template.Description.Chinese),
		}
		for _, sel := range t.Template.Machine.Tools {
			summary.Tools = append(summary.Tools, sel.Name.String())
		}
		resp.Templates = append(resp.Templates, summary)
	}
	return resp, nil
}

// GetTemplateConfig returns a Template's file as written: a user's, or else
// the built-in one.
func (s *Server) GetTemplateConfig(ctx context.Context, req *cagov1.GetTemplateConfigRequest) (*cagov1.GetTemplateConfigResponse, error) {
	f, err := s.svc.TemplateFile(ctx, req.GetName())
	if err != nil {
		return nil, toStatus(err)
	}
	return &cagov1.GetTemplateConfigResponse{Yaml: string(f.Data), BuiltIn: f.BuiltIn}, nil
}

// ListTools lists the Tool catalog.
func (s *Server) ListTools(ctx context.Context, _ *cagov1.ListToolsRequest) (*cagov1.ListToolsResponse, error) {
	list, problems, err := s.svc.ListTools(ctx)
	if err != nil {
		return nil, toStatus(err)
	}
	resp := &cagov1.ListToolsResponse{Problems: toProblems(problems)}
	for _, t := range list {
		d := t.Definition
		summary := &cagov1.ToolSummary{
			Name: d.Name.String(), Description: controlchar.ToSpaces(d.Description.English), DescriptionZh: controlchar.ToSpaces(d.Description.Chinese),
			BuiltIn: t.BuiltIn, Default: d.Default, Versions: d.Versions, Updatable: strings.TrimSpace(d.Update) != "",
			Preinstalled: d.Preinstalled(d.DefaultVersion()),
		}
		for _, req := range d.Requires {
			summary.Requires = append(summary.Requires, req.String())
		}
		resp.Tools = append(resp.Tools, summary)
	}
	return resp, nil
}

func toScope(s *cagov1.SecretScope) (app.SecretScope, error) {
	switch owner := s.GetOwner().(type) {
	case *cagov1.SecretScope_Machine:
		return app.MachineScope(owner.Machine), nil
	case *cagov1.SecretScope_Identity:
		return app.IdentityScope(owner.Identity), nil
	default:
		return app.SecretScope{}, status.Error(codes.InvalidArgument, "a secret scope (machine or identity) is required")
	}
}

func toMachineSummary(s app.MachineSummary) *cagov1.MachineSummary {
	m := s.Machine
	summary := &cagov1.MachineSummary{
		Name:        m.Name.String(),
		DisplayName: controlchar.ToSpaces(m.DisplayName),
		Status:      toStatusEnum(s.Status),
		Cpus:        int32(m.Resources.CPUs), //nolint:gosec // validated small value
		Memory:      m.Resources.Memory.String(),
		Disk:        m.Resources.Disk.String(),
		EgressMode:  string(m.Egress.Mode()),
	}
	if m.Identity != nil {
		summary.Identity = m.Identity.String()
	}
	if u := s.Usage; u != nil {
		summary.DiskUsed = &u.Disk
		if !u.Started.IsZero() {
			started := u.Started.Unix()
			summary.StartedUnix = &started
		}
	}
	return summary
}

func toStatusEnum(s app.Status) cagov1.MachineStatus {
	switch s {
	case app.StatusNotCreated:
		return cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED
	case app.StatusStopped:
		return cagov1.MachineStatus_MACHINE_STATUS_STOPPED
	case app.StatusRunning:
		return cagov1.MachineStatus_MACHINE_STATUS_RUNNING
	case app.StatusBroken:
		return cagov1.MachineStatus_MACHINE_STATUS_BROKEN
	case app.StatusStarting:
		return cagov1.MachineStatus_MACHINE_STATUS_STARTING
	case app.StatusStopping:
		return cagov1.MachineStatus_MACHINE_STATUS_STOPPING
	default:
		return cagov1.MachineStatus_MACHINE_STATUS_UNSPECIFIED
	}
}

func toProblems(problems []domain.LoadProblem) []*cagov1.LoadProblem {
	out := make([]*cagov1.LoadProblem, 0, len(problems))
	for _, p := range problems {
		out = append(out, &cagov1.LoadProblem{Name: p.Name, Message: p.Err.Error()})
	}
	return out
}
