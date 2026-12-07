// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// MachineDetail is what the details of a Machine show beyond its row in the
// list: its configuration and, while it runs, its Port Forwards and the sync
// of its synced Mounts. Its state, progress and failure are the row's.
type MachineDetail struct {
	Name     string `json:"name"`
	Display  string `json:"display,omitempty"`
	Identity string `json:"identity,omitempty"`

	Resources  Resources `json:"resources"`
	Image      ImageKind `json:"image"`
	Egress     Egress    `json:"egress"`
	HostAccess []int     `json:"hostAccess"`
	// DefaultTools is whether the default Tools are installed, besides Tools.
	DefaultTools bool         `json:"defaultTools"`
	Tools        []ToolChoice `json:"tools"`
	// InstalledTools are the Tools it gets when it next starts, in the
	// order they are installed: the selected ones, the default ones, those
	// they require and those its language needs.
	InstalledTools []InstalledTool `json:"installedTools"`
	// ToolsError is why InstalledTools could not be worked out, e.g. a
	// selected Tool no longer defined; the rest of the details stand.
	ToolsError *ServiceError `json:"toolsError,omitempty"`

	// Ports are the Port Forwards by port in the Machine: those it has
	// while it runs, and the rules of the configuration, listening or not.
	Ports []PortForward `json:"ports"`
	// Mounts are the Identity's and the Machine's, by target.
	Mounts []Mount `json:"mounts"`
}

// Resources are what the Machine is given of the host, as configured.
type Resources struct {
	CPUs   int    `json:"cpus"`
	Memory string `json:"memory"` // e.g. "8GiB"
	Disk   string `json:"disk"`   // the disk's size
}

// ImageKind is the Image a Machine boots from.
type ImageKind string

// The Images.
const (
	ImageGolden  ImageKind = "golden"
	ImageMinimal ImageKind = "minimal"
)

// EgressMode is how a Machine reaches the network.
type EgressMode string

// The Egress modes.
const (
	EgressDirect  EgressMode = "direct"
	EgressProxy   EgressMode = "proxy"
	EgressOffline EgressMode = "offline"
)

// Egress is a Machine's Egress.
type Egress struct {
	Mode EgressMode `json:"mode"`
	// Proxy is the proxy's URL, its password hidden, in mode proxy.
	Proxy string `json:"proxy,omitempty"`
}

// ToolChoice is a Tool the configuration asks for, with its version if it
// names one.
type ToolChoice struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// ToolSource is why a Machine gets a Tool.
type ToolSource string

// The reasons for a Tool, the main one first when there are several.
const (
	ToolSelected   ToolSource = "selected"
	ToolDefault    ToolSource = "default"
	ToolDependency ToolSource = "dependency" // another Tool requires it
	ToolLocale     ToolSource = "locale"     // the Machine's language needs it
)

var toolSourceOrder = []ToolSource{ToolSelected, ToolDefault, ToolDependency, ToolLocale}

// InstalledTool is a Tool a Machine gets, and why.
type InstalledTool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// Source is the main reason, the first of Sources.
	Source  ToolSource   `json:"source"`
	Sources []ToolSource `json:"sources"`
}

// PortForward is one Port Forward as the UI shows it.
type PortForward struct {
	Protocol  string `json:"protocol"` // "tcp" or "udp"
	GuestPort int    `json:"guestPort"`
	// Host is where it listens on the host, e.g. "127.0.0.1:3000"; empty
	// while it does not.
	Host string `json:"host,omitempty"`
	// Rule is set for a Port Forward the configuration asks for, which
	// stays listed while it does not listen.
	Rule bool `json:"rule"`
	// LAN is set when it is open to the local network, not just this host.
	LAN bool `json:"lan"`
	// MovedFrom is the host port it asked for, when it listens on another
	// because that one was taken.
	MovedFrom int `json:"movedFrom,omitempty"`
	// Failure is why it could not listen, localized.
	Failure string `json:"failure,omitempty"`
}

// Mount is one Mount of a Machine.
type Mount struct {
	Host     string `json:"host"`
	Target   string `json:"target"`
	Writable bool   `json:"writable"`
	// Sync is set for a synced Mount, unset for a shared one.
	Sync bool `json:"sync"`
	// FromIdentity is set for a Mount of the Machine's Identity.
	FromIdentity bool `json:"fromIdentity"`
	// SyncStatus is how a synced Mount's sync goes, while the Machine runs.
	SyncStatus *MountSync `json:"syncStatus,omitempty"`
}

// SyncPhase is where a synced Mount's sync is.
type SyncPhase string

// The phases of a sync.
const (
	// SyncConnecting: reaching both sides, at the start or after losing one.
	SyncConnecting SyncPhase = "connecting"
	// SyncSyncing: looking for or copying changes.
	SyncSyncing SyncPhase = "syncing"
	// SyncSynced: both sides agree; it watches for changes.
	SyncSynced SyncPhase = "synced"
	// SyncFailed: it stopped or keeps failing; Message says why.
	SyncFailed SyncPhase = "failed"
)

// MountSync is how the sync of one synced Mount goes.
type MountSync struct {
	Target string    `json:"target"`
	Phase  SyncPhase `json:"phase"`
	// Done and Total count the files being copied, while some are.
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
	// Conflicts are paths changed on both sides, neither overwritten.
	Conflicts []string `json:"conflicts,omitempty"`
	// Problems are paths that could not be read or written, with why.
	Problems []string `json:"problems,omitempty"`
	// Message is why it failed, as the sync reports it.
	Message string `json:"message,omitempty"`
}

// installedTools asks cagod for the Tools the Machine gets; an error is
// returned for the details to show, not to fail them.
func (s *MachineService) installedTools(ctx context.Context, c cagov1.CagoServiceClient, name string) ([]InstalledTool, *ServiceError) {
	resp, err := c.GetMachineTools(ctx, &cagov1.GetMachineToolsRequest{Name: name})
	if err != nil {
		return []InstalledTool{}, s.b.uiErrorAbout(err, name)
	}
	tools := make([]InstalledTool, 0, len(resp.GetTools()))
	for _, t := range resp.GetTools() {
		tool := InstalledTool{Name: t.GetName(), Version: t.GetVersion(), Sources: []ToolSource{}}
		for _, src := range t.GetSources() {
			if source, ok := toolSources[src]; ok && !slices.Contains(tool.Sources, source) {
				tool.Sources = append(tool.Sources, source)
			}
		}
		slices.SortFunc(tool.Sources, func(a, b ToolSource) int {
			return cmp.Compare(slices.Index(toolSourceOrder, a), slices.Index(toolSourceOrder, b))
		})
		if len(tool.Sources) > 0 {
			tool.Source = tool.Sources[0]
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

var toolSources = map[cagov1.ToolSource]ToolSource{
	cagov1.ToolSource_TOOL_SOURCE_SELECTED:   ToolSelected,
	cagov1.ToolSource_TOOL_SOURCE_DEFAULT:    ToolDefault,
	cagov1.ToolSource_TOOL_SOURCE_DEPENDENCY: ToolDependency,
	cagov1.ToolSource_TOOL_SOURCE_LOCALE:     ToolLocale,
}

// Detail returns the named Machine's details.
func (s *MachineService) Detail(ctx context.Context, name string) (MachineDetail, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return MachineDetail{}, err
	}
	m, err := machineConfig(ctx, c, name)
	if err != nil {
		return MachineDetail{}, s.b.uiErrorAbout(err, name)
	}
	d := MachineDetail{
		Name:    m.Name.String(),
		Display: m.DisplayName,
		Resources: Resources{
			CPUs: m.Resources.CPUs, Memory: m.Resources.Memory.String(), Disk: m.Resources.Disk.String(),
		},
		Image:        ImageKind(cmp.Or(m.Image, domain.GoldenImage)),
		Egress:       Egress{Mode: EgressMode(m.Egress.Mode())},
		HostAccess:   []int{},
		DefaultTools: m.DefaultTools,
		Tools:        []ToolChoice{},
	}
	if p, ok := m.Egress.Proxy(); ok {
		d.Egress.Proxy = p.String()
	}
	for _, p := range m.HostAccess.Ports() {
		d.HostAccess = append(d.HostAccess, int(p.Number()))
	}
	for _, t := range m.Tools {
		d.Tools = append(d.Tools, ToolChoice{Name: t.Name.String(), Version: t.Version})
	}
	d.InstalledTools, d.ToolsError = s.installedTools(ctx, c, name)
	var identity *domain.Layer
	if m.Identity != nil {
		d.Identity = m.Identity.String()
		identity = identityLayer(ctx, c, d.Identity)
	}
	d.Mounts = mounts(identity, m.Layer)

	// A Machine that is not running has neither: an error says so.
	var running []*cagov1.PortStatus
	if resp, err := c.ListPorts(ctx, &cagov1.ListPortsRequest{Machine: name}); err == nil {
		running = resp.GetPorts()
	}
	d.Ports = s.portForwards(m.PortForwards, running)
	if resp, err := c.GetMountSync(ctx, &cagov1.GetMountSyncRequest{Machine: name}); err == nil {
		for _, st := range resp.GetMounts() {
			sync := mountSync(st)
			if i := slices.IndexFunc(d.Mounts, func(m Mount) bool { return m.Sync && m.Target == sync.Target }); i >= 0 {
				d.Mounts[i].SyncStatus = &sync
			}
		}
	}
	return d, nil
}

// machineConfig reads and parses the named Machine's configuration.
func machineConfig(ctx context.Context, c cagov1.CagoServiceClient, name string) (domain.Machine, error) {
	resp, err := c.GetMachineConfig(ctx, &cagov1.GetMachineConfigRequest{Name: name})
	if err != nil {
		return domain.Machine{}, err
	}
	return config.ParseMachine([]byte(resp.GetYaml()))
}

// identityLayer returns the named Identity's layer, nil if it cannot be read:
// the details then show the Machine's own Mounts only.
func identityLayer(ctx context.Context, c cagov1.CagoServiceClient, name string) *domain.Layer {
	resp, err := c.GetIdentityConfig(ctx, &cagov1.GetIdentityConfigRequest{Name: name})
	if err != nil {
		return nil
	}
	id, err := config.ParseIdentity([]byte(resp.GetYaml()))
	if err != nil {
		return nil
	}
	layer := id.EffectiveLayer()
	return &layer
}

// mounts combines the Identity's Mounts with the Machine's as a start does;
// if they cannot be combined, which a start would refuse, the Machine's own.
func mounts(identity *domain.Layer, machine domain.Layer) []Mount {
	list := machine.Mounts
	if combined, err := domain.Combine(identity, machine); err == nil {
		list = combined.Mounts
	}
	out := []Mount{}
	for _, m := range list {
		own := slices.ContainsFunc(machine.Mounts, func(o domain.Mount) bool { return o.Target == m.Target })
		out = append(out, Mount{
			Host: m.Host.String(), Target: m.Target.String(), Writable: m.Writable, Sync: m.Sync, FromIdentity: !own,
		})
	}
	return out
}

// portForwards lists the running Port Forwards with the rules that do not
// listen, by port in the Machine, then protocol.
func (s *MachineService) portForwards(rules []domain.PortForward, running []*cagov1.PortStatus) []PortForward {
	out := []PortForward{}
	listed := map[int]bool{}
	for _, p := range running {
		pf := s.b.portForward(rules, p)
		if pf.Protocol == "tcp" {
			listed[pf.GuestPort] = true
		}
		out = append(out, pf)
	}
	for _, r := range rules {
		if !listed[int(r.Guest.Number())] {
			out = append(out, PortForward{Protocol: "tcp", GuestPort: int(r.Guest.Number()), Rule: true, LAN: r.LAN})
		}
	}
	slices.SortFunc(out, func(a, b PortForward) int {
		return cmp.Or(cmp.Compare(a.GuestPort, b.GuestPort), cmp.Compare(a.Protocol, b.Protocol))
	})
	return out
}

// portForward is p as the UI shows it, given the configuration's rules.
func (b *Backend) portForward(rules []domain.PortForward, p *cagov1.PortStatus) PortForward {
	pf := PortForward{Protocol: p.GetProtocol(), GuestPort: port(p.GetGuestAddress())}
	wanted := pf.GuestPort
	if i := slices.IndexFunc(rules, func(r domain.PortForward) bool { return int(r.Guest.Number()) == pf.GuestPort }); i >= 0 && pf.Protocol == "tcp" {
		pf.Rule, pf.LAN = true, rules[i].LAN
		wanted = int(rules[i].Host.Number())
	}
	if e := p.GetError(); e != "" {
		pf.Failure = b.printer().T("error.generic", e)
		return pf
	}
	pf.Host = p.GetHostAddress()
	if host, _, err := net.SplitHostPort(pf.Host); err == nil {
		if ip, err := netip.ParseAddr(host); err == nil && ip.IsUnspecified() {
			pf.LAN = true
		}
	}
	if got := port(pf.Host); got != 0 && got != wanted {
		pf.MovedFrom = wanted
	}
	return pf
}

// port is the port of a "host:port" address, 0 if it has none.
func port(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(p)
	return n
}

// mountSync is a Mount's sync as the UI shows it. The state is the sync's
// own description of what it does (Mutagen's).
func mountSync(st *cagov1.MountSync) MountSync {
	out := MountSync{Target: st.GetTarget(), Conflicts: st.GetConflicts(), Problems: st.GetProblems()}
	state := st.GetState()
	switch {
	case st.GetError() != "":
		out.Phase, out.Message = SyncFailed, st.GetError()
	case strings.HasPrefix(state, "Halted"):
		out.Phase, out.Message = SyncFailed, state
	case state == "starting" || state == "Disconnected" || strings.HasPrefix(state, "Connecting"):
		out.Phase = SyncConnecting
	case state == "Watching for changes":
		out.Phase = SyncSynced
	default:
		out.Phase = SyncSyncing
		var done, total int64
		if _, err := fmt.Sscanf(st.GetProgress(), "%d/%d files", &done, &total); err == nil {
			out.Done, out.Total = done, total
		}
	}
	return out
}
