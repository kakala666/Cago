// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/kakala666/cago/internal/domain"
)

type machineFile struct {
	APIVersion  string `yaml:"apiVersion"`
	Kind        string `yaml:"kind"`
	Name        string `yaml:"name"`
	DisplayName string `yaml:"displayName,omitempty"`
	MachineBody `yaml:",inline"`
}

// MachineBody is the part of a Machine shared by machine.yaml and template files.
type MachineBody struct {
	Identity     string            `yaml:"identity,omitempty"`
	Resources    *resourcesFile    `yaml:"resources,omitempty"`
	Egress       *egressFile       `yaml:"egress,omitempty"`
	HostAccess   []int             `yaml:"hostAccess,omitempty"`
	PortForwards []portForwardFile `yaml:"portForwards,omitempty"`
	Locale       *localeFile       `yaml:"locale,omitempty"`
	Agents       []agentFile       `yaml:"agents,omitempty"`
	// Image is "golden" (the default) or "minimal".
	Image string `yaml:"image,omitempty"`
	// DefaultTools is on unless set to false.
	DefaultTools *bool `yaml:"defaultTools,omitempty"`
	// Tools are names ("bun") or one-entry maps of a name to a version
	// ("node: 22").
	Tools     []any  `yaml:"tools,omitempty"`
	Workspace string `yaml:"workspace,omitempty"`
	// WorkspaceSync is on unless set to false.
	WorkspaceSync *bool `yaml:"workspaceSync,omitempty"`
	LayerFile     `yaml:",inline"`
	AutoStart     bool   `yaml:"autoStart,omitempty"`
	IdleStop      string `yaml:"idleStop,omitempty"`
}

type resourcesFile struct {
	CPUs   int    `yaml:"cpus,omitempty"`
	Memory string `yaml:"memory,omitempty"`
	Disk   string `yaml:"disk,omitempty"`
}

type egressFile struct {
	Mode  string `yaml:"mode,omitempty"`
	Proxy string `yaml:"proxy,omitempty"`
}

type portForwardFile struct {
	Guest int  `yaml:"guest"`
	Host  int  `yaml:"host,omitempty"`
	LAN   bool `yaml:"lan,omitempty"`
}

type localeFile struct {
	Language string `yaml:"language,omitempty"`
	Timezone string `yaml:"timezone,omitempty"`
}

type agentFile struct {
	Name       string `yaml:"name"`
	AutoUpdate bool   `yaml:"autoUpdate,omitempty"`
}

// LayerFile is the part shared by machine.yaml and identity.yaml.
type LayerFile struct {
	Env              map[string]string `yaml:"env,omitempty"`
	Secrets          []string          `yaml:"secrets,omitempty"`
	Mounts           []mountFile       `yaml:"mounts,omitempty"`
	ProvisionScripts []scriptFile      `yaml:"provisionScripts,omitempty"`
	StartupScripts   []scriptFile      `yaml:"startupScripts,omitempty"`
}

type mountFile struct {
	Host     string `yaml:"host"`
	Target   string `yaml:"target"`
	Writable bool   `yaml:"writable,omitempty"`
}

type scriptFile struct {
	Content string `yaml:"content"`
	AsRoot  bool   `yaml:"asRoot,omitempty"`
}

// errProxyPasswordInFile is returned when a proxy URL in a file carries a
// password: passwords belong in the credential store as a Secret.
var errProxyPasswordInFile = errors.New("the proxy password must not be written in the file; store it as a secret")

// ParseMachine parses and validates a machine.yaml document.
func ParseMachine(data []byte) (domain.Machine, error) {
	var f machineFile
	if err := decode(data, "Machine", &f); err != nil {
		return domain.Machine{}, err
	}
	name, err := domain.ParseMachineName(f.Name)
	if err != nil {
		return domain.Machine{}, fieldErr("name", err)
	}
	m := domain.NewMachine(name)
	m.DisplayName = f.DisplayName
	if err := applyBody(&m, f.MachineBody); err != nil {
		return domain.Machine{}, err
	}
	if err := m.Validate(); err != nil {
		return domain.Machine{}, err
	}
	return m, nil
}

// applyBody converts the shared Machine fields onto m.
func applyBody(m *domain.Machine, f MachineBody) error {
	m.AutoStart = f.AutoStart
	steps := []func(*domain.Machine, MachineBody) error{
		applyIdentity, applyResources, applyEgress, applyNetwork, applyLocale,
		applyAgents, applyTools, applyMachineLayer, applyWorkspace, applyIdleStop,
	}
	for _, step := range steps {
		if err := step(m, f); err != nil {
			return err
		}
	}
	return nil
}

func applyIdentity(m *domain.Machine, f MachineBody) error {
	if f.Identity == "" {
		return nil
	}
	id, err := domain.ParseIdentityName(f.Identity)
	if err != nil {
		return fieldErr("identity", err)
	}
	m.Identity = &id
	return nil
}

func applyResources(m *domain.Machine, f MachineBody) error {
	if f.Resources == nil {
		return nil
	}
	if f.Resources.CPUs != 0 {
		m.Resources.CPUs = f.Resources.CPUs
	}
	for _, s := range []struct {
		field, value string
		dst          *domain.Size
	}{
		{"resources.memory", f.Resources.Memory, &m.Resources.Memory},
		{"resources.disk", f.Resources.Disk, &m.Resources.Disk},
	} {
		if s.value == "" {
			continue
		}
		size, err := domain.ParseSize(s.value)
		if err != nil {
			return fieldErr(s.field, err)
		}
		*s.dst = size
	}
	return nil
}

func applyEgress(m *domain.Machine, f MachineBody) error {
	if f.Egress == nil {
		return nil
	}
	mode := domain.EgressDirect
	if f.Egress.Mode != "" {
		var err error
		if mode, err = domain.ParseEgressMode(f.Egress.Mode); err != nil {
			return fieldErr("egress.mode", err)
		}
	}
	switch {
	case mode != domain.EgressProxy && f.Egress.Proxy != "":
		return fieldErr("egress.proxy", fmt.Errorf("a proxy is only allowed with mode %q", domain.EgressProxy))
	case mode == domain.EgressProxy && f.Egress.Proxy == "":
		return fieldErr("egress.proxy", fmt.Errorf("mode %q requires a proxy", domain.EgressProxy))
	case mode == domain.EgressOffline:
		m.Egress = domain.OfflineEgress()
	case mode == domain.EgressProxy:
		p, err := domain.ParseProxy(f.Egress.Proxy)
		if err != nil {
			return fieldErr("egress.proxy", err)
		}
		if p.Password() != "" {
			return fieldErr("egress.proxy", errProxyPasswordInFile)
		}
		m.Egress = domain.ProxyEgress(p)
	}
	return nil
}

func applyNetwork(m *domain.Machine, f MachineBody) error {
	access, err := domain.NewHostAccess(f.HostAccess)
	if err != nil {
		return fieldErr("hostAccess", err)
	}
	m.HostAccess = access
	for i, pf := range f.PortForwards {
		guest, err := domain.ParsePort(pf.Guest)
		if err != nil {
			return fieldErr(fmt.Sprintf("portForwards[%d].guest", i), err)
		}
		forward, err := domain.NewPortForward(int(guest.Number()), pf.Host, pf.LAN)
		if err != nil {
			return fieldErr(fmt.Sprintf("portForwards[%d].host", i), err)
		}
		m.PortForwards = append(m.PortForwards, forward)
	}
	return nil
}

func applyLocale(m *domain.Machine, f MachineBody) error {
	if f.Locale == nil {
		return nil
	}
	if f.Locale.Language != "" {
		lang, err := domain.ParseLanguage(f.Locale.Language)
		if err != nil {
			return fieldErr("locale.language", err)
		}
		m.Locale.Language = lang
	}
	tz, err := domain.ParseTimezone(f.Locale.Timezone)
	if err != nil {
		return fieldErr("locale.timezone", err)
	}
	m.Locale.Timezone = tz
	return nil
}

func applyAgents(m *domain.Machine, f MachineBody) error {
	for i, a := range f.Agents {
		name, err := domain.ParseAgentName(a.Name)
		if err != nil {
			return fieldErr(fmt.Sprintf("agents[%d].name", i), err)
		}
		m.Agents = append(m.Agents, domain.AgentSelection{Name: name, AutoUpdate: a.AutoUpdate})
	}
	return nil
}

func applyTools(m *domain.Machine, f MachineBody) error {
	if f.Image != "" {
		kind, err := domain.ParseImageKind(f.Image)
		if err != nil {
			return fieldErr("image", err)
		}
		m.Image = kind
	}
	if f.DefaultTools != nil {
		m.DefaultTools = *f.DefaultTools
	}
	for i, entry := range f.Tools {
		sel, err := parseToolEntry(entry)
		if err != nil {
			return fieldErr(fmt.Sprintf("tools[%d]", i), err)
		}
		m.Tools = append(m.Tools, sel)
	}
	return nil
}

// parseToolEntry reads "bun" or "node: 22".
func parseToolEntry(entry any) (domain.ToolSelection, error) {
	var name, version string
	switch e := entry.(type) {
	case string:
		name = e
	case map[string]any:
		if len(e) != 1 {
			return domain.ToolSelection{}, errors.New(`write a tool as "name" or "name: version"`)
		}
		for k, v := range e {
			name, version = k, fmt.Sprint(v)
		}
	default:
		return domain.ToolSelection{}, errors.New(`write a tool as "name" or "name: version"`)
	}
	n, err := domain.ParseToolName(name)
	if err != nil {
		return domain.ToolSelection{}, err
	}
	return domain.ToolSelection{Name: n, Version: version}, nil
}

func applyMachineLayer(m *domain.Machine, f MachineBody) error {
	layer, err := parseLayer(f.LayerFile)
	if err != nil {
		return err
	}
	m.Layer = layer
	return nil
}

func applyWorkspace(m *domain.Machine, f MachineBody) error {
	if f.WorkspaceSync != nil {
		m.WorkspaceSync = *f.WorkspaceSync
	}
	if f.Workspace == "" {
		return nil
	}
	ws, err := domain.ParseGuestPath(f.Workspace)
	if err != nil {
		return fieldErr("workspace", err)
	}
	m.Workspace = ws
	return nil
}

func applyIdleStop(m *domain.Machine, f MachineBody) error {
	if f.IdleStop == "" {
		return nil
	}
	d, err := time.ParseDuration(f.IdleStop)
	if err != nil || d < 0 {
		return fieldErr("idleStop", fmt.Errorf("invalid duration %q, e.g. 30m or 2h", f.IdleStop))
	}
	m.IdleStop = d
	return nil
}

// parseLayer converts the shared env/secrets/mounts/scripts fields.
func parseLayer(f LayerFile) (domain.Layer, error) {
	var layer domain.Layer
	if len(f.Env) > 0 {
		layer.Env = map[string]string{}
	}
	for _, key := range slices.Sorted(maps.Keys(f.Env)) {
		if _, err := domain.ParseEnvName(key); err != nil {
			return domain.Layer{}, fieldErr("env."+key, err)
		}
		layer.Env[key] = f.Env[key]
	}
	for i, s := range f.Secrets {
		if _, err := domain.ParseEnvName(s); err != nil {
			return domain.Layer{}, fieldErr(fmt.Sprintf("secrets[%d]", i), err)
		}
		layer.Secrets = append(layer.Secrets, s)
	}
	for i, mf := range f.Mounts {
		host, err := domain.ParseHostPath(mf.Host)
		if err != nil {
			return domain.Layer{}, fieldErr(fmt.Sprintf("mounts[%d].host", i), err)
		}
		target, err := domain.ParseGuestPath(mf.Target)
		if err != nil {
			return domain.Layer{}, fieldErr(fmt.Sprintf("mounts[%d].target", i), err)
		}
		layer.Mounts = append(layer.Mounts, domain.Mount{Host: host, Target: target, Writable: mf.Writable})
	}
	layer.ProvisionScripts = scripts(f.ProvisionScripts)
	layer.StartupScripts = scripts(f.StartupScripts)
	return layer, nil
}

func scripts(files []scriptFile) []domain.Script {
	var out []domain.Script
	for _, s := range files {
		out = append(out, domain.Script{Content: s.Content, AsRoot: s.AsRoot})
	}
	return out
}
