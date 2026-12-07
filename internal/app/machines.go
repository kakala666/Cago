// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

// CreateMachineRequest describes a new Machine. Template and Identity are optional.
type CreateMachineRequest struct {
	Name        string
	DisplayName string
	Template    string
	Identity    string
}

// MissingSecretError reports a Secret without a value in the credential store.
type MissingSecretError struct {
	Name   string
	Origin domain.SecretOrigin
	Owner  string
}

func (e *MissingSecretError) Error() string {
	return fmt.Sprintf("secret %s of %s %q has no value in the credential store", e.Name, e.Origin, e.Owner)
}

// InsufficientMemoryError reports that the host has less free memory than a
// Machine about to start needs.
type InsufficientMemoryError struct {
	Machine   string
	Needed    domain.Size
	Available domain.Size
}

func (e *InsufficientMemoryError) Error() string {
	return fmt.Sprintf("machine %s needs %s of memory, but the host has only %s free", e.Machine, e.Needed, e.Available)
}

// ReadOnlyMountError is the Runtime refusing to start a Machine with a
// read-only Mount it cannot share read-only: virtiofs with QEMU, whose
// virtiofsd shares directories writable only. Cago does not start the
// Machine rather than share the Mount writable.
type ReadOnlyMountError struct {
	Machine string
	Target  string // the Mount's path in the Machine
}

func (e *ReadOnlyMountError) Error() string {
	return fmt.Sprintf("mount %s of machine %s is read-only, but this host shares Mounts over virtiofs, which cannot share a directory read-only; make it writable or synced",
		e.Target, e.Machine)
}

// NotRunningError reports an operation that needs a running Machine.
type NotRunningError struct {
	Machine string
}

func (e *NotRunningError) Error() string {
	return fmt.Sprintf("machine %s is not running", e.Machine)
}

// MachinePorts lists a running Machine's Port Forwards as they are: where
// each really listens on the host, and those that could not.
func (s *Service) MachinePorts(ctx context.Context, name string) ([]PortStatus, error) {
	m, err := s.load(name)
	if err != nil {
		return nil, err
	}
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return nil, err
	}
	if status != StatusRunning {
		return nil, &NotRunningError{Machine: m.Name.String()}
	}
	return s.d.Runtime.Ports(ctx, m.Name)
}

// PruneImages removes the downloaded images new Machines would no longer
// use: those of earlier releases, and any no longer reached through the
// configured mirrors.
func (s *Service) PruneImages(ctx context.Context) error {
	settings, err := s.d.Store.LoadSettings()
	if err != nil {
		return err
	}
	var keep []string
	for _, kind := range []domain.ImageKind{domain.GoldenImage, domain.MinimalImage} {
		image, err := s.d.Images.Image(ctx, kind)
		if err != nil {
			return err
		}
		image = image.WithMirrors(settings.ImageMirrors)
		keep = append(append(keep, image.Mirrors...), image.Location)
	}
	return s.d.Runtime.PruneImages(ctx, keep)
}

// MachineSync reports the sync of a running Machine's synced Mounts, none if
// it has none.
func (s *Service) MachineSync(ctx context.Context, name string) ([]MountSyncStatus, error) {
	m, err := s.load(name)
	if err != nil {
		return nil, err
	}
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return nil, err
	}
	if status != StatusRunning {
		return nil, &NotRunningError{Machine: m.Name.String()}
	}
	return s.d.Runtime.MountSync(ctx, m.Name)
}

// MachineSummary is a Machine with its run-time status.
type MachineSummary struct {
	Machine domain.Machine
	Status  Status
	// Usage is what it uses of the host, Started set only while it runs;
	// nil if the Runtime could not tell.
	Usage *MachineUsage
	// Tools are the names of the Tools it gets at start, as MachineTools
	// resolves them; none if they cannot be resolved.
	Tools []string
}

// CreateMachine stores a new Machine configuration. The VM is created on first start.
func (s *Service) CreateMachine(ctx context.Context, req CreateMachineRequest) (domain.Machine, error) {
	m, text, err := s.NewMachine(ctx, req)
	if err != nil {
		return domain.Machine{}, err
	}
	if _, err := s.CreateMachineFrom(ctx, m, text); err != nil {
		return domain.Machine{}, err
	}
	return m, nil
}

// NewMachine is the configuration CreateMachine would store for req,
// without storing it: the Template's, with the name, display name and
// Identity of req. text is the Template's file, which the Machine's is
// made from, keeping what it writes; nil without a Template.
func (s *Service) NewMachine(ctx context.Context, req CreateMachineRequest) (m domain.Machine, text []byte, _ error) {
	name, err := domain.ParseMachineName(req.Name)
	if err != nil {
		return domain.Machine{}, nil, err
	}
	m = domain.NewMachine(name)
	if req.Template != "" {
		tpl, err := s.TemplateFile(ctx, req.Template)
		if err != nil {
			return domain.Machine{}, nil, err
		}
		m, text = tpl.Template.Instantiate(name), tpl.Data
	}
	m.DisplayName = req.DisplayName
	if req.Identity != "" {
		id, err := domain.ParseIdentityName(req.Identity)
		if err != nil {
			return domain.Machine{}, nil, err
		}
		m.Identity = &id
	}
	return m, text, nil
}

// CreateMachineFrom stores a new Machine with the whole configuration m,
// if it is valid with its Identity and the Tool catalog, and returns the
// version stored; an invalid one stores nothing. text is m as written (see
// Store.CreateMachine), nil to write only what m sets. Unlike a change to
// an existing Machine, its resources are not compared with anything. The
// VM is created on first start.
func (s *Service) CreateMachineFrom(_ context.Context, m domain.Machine, text []byte) (string, error) {
	if err := domain.CheckText("displayName", m.DisplayName); err != nil {
		return "", err
	}
	if err := s.check(m); err != nil {
		return "", err
	}
	defer s.lockMachine(m.Name.String())()
	version, err := s.d.Store.CreateMachine(m, text)
	if err != nil {
		return "", err
	}
	s.publish(m.Name, MachineCreated, nil)
	return version, nil
}

// checkMemory refuses to start a stopped Machine the host has too little free
// memory for: starting it anyway would make both the host and the Machine
// swap. A running Machine already has its memory; unknown free memory is not checked.
func (s *Service) checkMemory(ctx context.Context, m domain.Machine) error {
	free, known := s.d.Host.AvailableMemory()
	if !known || m.Resources.Memory.Bytes() <= free.Bytes() {
		return nil
	}
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil || status == StatusRunning {
		return err
	}
	return &InsufficientMemoryError{Machine: m.Name.String(), Needed: m.Resources.Memory, Available: free}
}

// StartMachine starts a Machine, creating its VM on first start.
func (s *Service) StartMachine(ctx context.Context, name string) error {
	m, err := s.load(name)
	if err != nil {
		return err
	}
	spec, err := s.spec(ctx, m)
	if err != nil {
		return err
	}
	if err := s.checkMemory(ctx, m); err != nil {
		return err
	}
	return s.transition(ctx, m.Name, StatusStarting, MachineStarting, MachineRunning, func() error {
		return s.d.Runtime.Start(ctx, spec, func(p StartProgress) {
			s.events.publish(Event{Machine: m.Name.String(), Progress: &p})
		})
	})
}

// StopMachine stops a Machine.
func (s *Service) StopMachine(ctx context.Context, name string) error {
	m, err := s.load(name)
	if err != nil {
		return err
	}
	return s.stop(ctx, m.Name)
}

func (s *Service) stop(ctx context.Context, name domain.MachineName) error {
	return s.transition(ctx, name, StatusStopping, MachineStopping, MachineStopped, func() error {
		return s.d.Runtime.Stop(ctx, name)
	})
}

// DeleteMachine stops (if needed) and deletes a Machine's VM and configuration.
func (s *Service) DeleteMachine(ctx context.Context, name string) error {
	m, err := s.load(name)
	if err != nil {
		return err
	}
	status, err := s.d.Runtime.Status(ctx, m.Name)
	if err != nil {
		return err
	}
	if status == StatusRunning {
		if err := s.stop(ctx, m.Name); err != nil {
			return err
		}
	}
	if err := s.d.Runtime.Delete(ctx, m.Name); err != nil {
		return err
	}
	if err := s.d.Store.DeleteMachine(m.Name); err != nil {
		return err
	}
	s.publish(m.Name, MachineDeleted, nil)
	if err := s.forgetSecrets(ctx, domain.FromProxy, m.Name.String(), []string{domain.ProxyPasswordName}); err != nil {
		return err
	}
	return s.forgetSecrets(ctx, domain.FromMachine, m.Name.String(), m.Layer.Secrets)
}

// UpdateMachine applies change to a Machine's configuration and saves it if
// the result is valid. Changes take effect on the next start. A proxy
// password left behind is a ProxyPasswordLeftError, as for ReplaceMachine.
func (s *Service) UpdateMachine(ctx context.Context, name string, change func(*domain.Machine) error) error {
	_, err := s.updateMachine(ctx, name, "", nil, change)
	return err
}

// updateMachine is UpdateMachine for a caller that read the configuration
// at version ("" not to check): it fails with ConfigChangedError if the
// configuration changed since. It returns the version saved. text, if not
// nil, is the changed configuration as written, saved as written. Once
// saved, it deletes the proxy password if the new Egress no longer takes
// it; failing that, it returns the version saved with
// ProxyPasswordLeftError.
func (s *Service) updateMachine(ctx context.Context, name, version string, text []byte, change func(*domain.Machine) error) (string, error) {
	n, err := domain.ParseMachineName(name)
	if err != nil {
		return "", err
	}
	defer s.lockMachine(n.String())()
	before, current, err := s.d.Store.LoadMachineVersion(n)
	if err != nil {
		return "", err
	}
	if err := checkVersion(MachineConfig, n.String(), version, current); err != nil {
		return "", err
	}
	after := before
	if err := change(&after); err != nil {
		return "", err
	}
	if after.Name != before.Name {
		return "", errors.New("a Machine cannot be renamed")
	}
	// Refused when saved, not when read: a display name written before
	// stays until it is changed.
	if after.DisplayName != before.DisplayName {
		if err := domain.CheckText("displayName", after.DisplayName); err != nil {
			return "", err
		}
	}
	if err := domain.ValidateResourceChange(before.Resources, after.Resources); err != nil {
		return "", err
	}
	if err := s.check(after); err != nil {
		return "", err
	}
	saved, err := s.saveMachine(after, text)
	if err != nil {
		return "", err
	}
	return saved, s.forgetStaleProxyPassword(ctx, before, after)
}

// saveMachine saves an existing Machine, with text as Store.SaveMachine,
// and publishes the change. Call it while holding the Machine's lock.
func (s *Service) saveMachine(m domain.Machine, text []byte) (string, error) {
	saved, err := s.d.Store.SaveMachine(m, text)
	if err != nil {
		return "", err
	}
	s.events.publish(Event{Machine: m.Name.String(), Config: &ConfigChange{Version: saved}})
	return saved, nil
}

// ListMachines lists Machines with their status: starting or stopping while
// a start or stop is in progress, otherwise the Runtime's. Configuration
// files that cannot be loaded are reported as problems. Each comes with its
// usage of the host, unknown where the Runtime cannot tell.
func (s *Service) ListMachines(ctx context.Context) ([]MachineSummary, []domain.LoadProblem, error) {
	machines, problems := s.d.Store.ListMachines()
	// Without a catalog, the Machines are listed without their Tools.
	catalog, _ := s.toolCatalog()
	list := make([]MachineSummary, 0, len(machines))
	for _, m := range machines {
		status, err := s.status(ctx, m.Name)
		if err != nil {
			return nil, nil, err
		}
		list = append(list, MachineSummary{
			Machine: m, Status: status, Usage: s.usage(ctx, m.Name, status), Tools: s.toolNames(m, catalog),
		})
	}
	return list, problems, nil
}

// usage is the Machine's usage of the host, nil if the Runtime cannot tell:
// not worth failing a list for. It has started only if it runs.
func (s *Service) usage(ctx context.Context, name domain.MachineName, status Status) *MachineUsage {
	u, err := s.d.Runtime.Usage(ctx, name)
	if err != nil {
		return nil
	}
	if status != StatusRunning {
		u.Started = time.Time{}
	}
	return &u
}

func (s *Service) load(name string) (domain.Machine, error) {
	n, err := domain.ParseMachineName(name)
	if err != nil {
		return domain.Machine{}, err
	}
	return s.d.Store.LoadMachine(n)
}

// TemplateFile is a Template with its file as written, which leaves out
// what the Template does not set.
type TemplateFile struct {
	Template domain.Template
	Data     []byte
	BuiltIn  bool
}

// TemplateFile reads the named Template and its file: a user's first, then
// a built-in one, as ListTemplates lists them.
func (s *Service) TemplateFile(_ context.Context, name string) (TemplateFile, error) {
	n, err := domain.ParseTemplateName(name)
	if err != nil {
		return TemplateFile{}, err
	}
	tpl, data, err := s.d.Store.LoadTemplateFile(n)
	if !errors.Is(err, domain.ErrNotFound) {
		return TemplateFile{Template: tpl, Data: data}, err
	}
	tpl, data, err = s.d.Catalog.TemplateFile(n)
	if err != nil {
		return TemplateFile{}, err
	}
	return TemplateFile{Template: tpl, Data: data, BuiltIn: true}, nil
}

// identityLayer loads the Machine's Identity layer, or nil if none is bound.
func (s *Service) identityLayer(m domain.Machine) (*domain.Layer, error) {
	if m.Identity == nil {
		return nil, nil
	}
	id, err := s.d.Store.LoadIdentity(*m.Identity)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, &domain.UnknownIdentityError{Identity: *m.Identity}
	}
	if err != nil {
		return nil, err
	}
	layer := id.EffectiveLayer()
	return &layer, nil
}

// check validates a Machine together with its Identity and the Tool catalog.
func (s *Service) check(m domain.Machine) error {
	if err := m.Validate(); err != nil {
		return err
	}
	_, _, err := s.resolve(m)
	return err
}

// resolve combines the Machine with its Identity and resolves its Tools.
func (s *Service) resolve(m domain.Machine) (domain.Combined, []domain.ResolvedTool, error) {
	layer, err := s.identityLayer(m)
	if err != nil {
		return domain.Combined{}, nil, err
	}
	combined, err := domain.Combine(layer, m.Layer)
	if err != nil {
		return domain.Combined{}, nil, namingIdentity(err, m.Identity)
	}
	tools, err := s.tools(m)
	if err != nil {
		return domain.Combined{}, nil, err
	}
	return combined, tools, nil
}

// namingIdentity is err, from combining a Machine with its Identity, naming
// the Identity if err is about one of its Mounts.
func namingIdentity(err error, identity *domain.IdentityName) error {
	if identity == nil {
		return err
	}
	if e, ok := errors.AsType[*domain.MountConflictError](err); ok &&
		(e.At.Owner == domain.OwnedByIdentity || e.OtherAt.Owner == domain.OwnedByIdentity) {
		e.Identity = identity.String()
	}
	if e, ok := errors.AsType[*domain.SyncMountError](err); ok && e.At.Owner == domain.OwnedByIdentity {
		e.Identity = identity.String()
	}
	return err
}

// spec assembles the MachineSpec: combined layers, resolved Tools and
// Locale, the image and the Secret values.
func (s *Service) spec(ctx context.Context, m domain.Machine) (MachineSpec, error) {
	// Resolved first: the language selects Tools.
	m = s.withHostLanguage(m)
	if m.Locale.Timezone.FollowsHost() {
		m.Locale.Timezone = s.d.Host.Timezone()
	}
	combined, tools, err := s.resolve(m)
	if err != nil {
		return MachineSpec{}, err
	}
	image, err := s.d.Images.Image(ctx, m.Image)
	if err != nil {
		return MachineSpec{}, err
	}
	settings, err := s.d.Store.LoadSettings()
	if err != nil {
		return MachineSpec{}, err
	}
	image = image.WithMirrors(settings.ImageMirrors)
	if m.Egress.Mode() == domain.EgressOffline {
		if missing := domain.ToolsToDownload(tools, image.Kind); len(missing) > 0 {
			return MachineSpec{}, &OfflineToolsError{Machine: m.Name.String(), Tools: missing}
		}
	}
	secrets := map[string]string{}
	for name, origin := range combined.Secrets {
		owner := m.Name.String()
		if origin == domain.FromIdentity {
			owner = m.Identity.String()
		}
		value, err := s.d.Secrets.Secret(ctx, origin, owner, name)
		if errors.Is(err, domain.ErrNotFound) {
			return MachineSpec{}, &MissingSecretError{Name: name, Origin: origin, Owner: owner}
		}
		if err != nil {
			return MachineSpec{}, err
		}
		secrets[name] = value
	}
	var ssh domain.SSHConfig
	if m.Identity != nil {
		id, err := s.d.Store.LoadIdentity(*m.Identity)
		if err != nil {
			return MachineSpec{}, err
		}
		ssh = id.SSH
	}
	return MachineSpec{
		Machine: m, Combined: combined, Tools: tools, Image: image, Secrets: secrets, SSH: ssh,
	}, nil
}

// withHostLanguage replaces a language that follows the host by the host's,
// which selects the Tools it needs.
func (s *Service) withHostLanguage(m domain.Machine) domain.Machine {
	if m.Locale.Language.FollowsHost() {
		m.Locale.Language = s.d.Host.Language()
	}
	return m
}

// tools resolves the Machine's Tools in the built-in catalog merged with the
// user's.
func (s *Service) tools(m domain.Machine) ([]domain.ResolvedTool, error) {
	catalog, err := s.toolCatalog()
	if err != nil {
		return nil, err
	}
	return domain.ResolveMachineTools(m, catalog)
}

// toolCatalog is the built-in catalog of Tools merged with the user's.
func (s *Service) toolCatalog() ([]domain.ToolDefinition, error) {
	builtin, err := s.d.Catalog.Tools()
	if err != nil {
		return nil, err
	}
	user, _ := s.d.Store.ListTools()
	return domain.MergeToolCatalogs(builtin, user)
}

// toolNames are the names of the Tools the Machine gets at start, as
// MachineTools resolves them; none if they cannot be resolved.
func (s *Service) toolNames(m domain.Machine, catalog []domain.ToolDefinition) []string {
	tools, err := domain.ResolveMachineTools(s.withHostLanguage(m), catalog)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Definition.Name.String())
	}
	return names
}

// OfflineToolsError reports an Offline Machine whose Tools its image lacks:
// it could not download them.
type OfflineToolsError struct {
	Machine string
	Tools   []string
}

func (e *OfflineToolsError) Error() string {
	return fmt.Sprintf("machine %s is offline, but needs to download these tools: %s",
		e.Machine, strings.Join(e.Tools, ", "))
}
