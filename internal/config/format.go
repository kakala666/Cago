// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"maps"
	"strconv"
	"time"

	"github.com/goccy/go-yaml"

	"github.com/kakala666/cago/internal/domain"
)

// FormatMachine renders a Machine as a machine.yaml document. Resources and the
// Egress mode are always written so the file shows the effective settings.
func FormatMachine(m domain.Machine) ([]byte, error) {
	return encode(machineFile{
		APIVersion:  APIVersion,
		Kind:        "Machine",
		Name:        m.Name.String(),
		DisplayName: m.DisplayName,
		MachineBody: formatBody(m),
	})
}

// formatBody converts the shared Machine fields.
func formatBody(m domain.Machine) MachineBody {
	f := MachineBody{
		Resources: &resourcesFile{
			CPUs:   m.Resources.CPUs,
			Memory: m.Resources.Memory.String(),
			Disk:   m.Resources.Disk.String(),
		},
		Egress:    &egressFile{Mode: string(m.Egress.Mode())},
		LayerFile: formatLayer(m.Layer),
		Workspace: m.Workspace.String(),
		AutoStart: m.AutoStart,
		IdleStop:  formatDuration(m.IdleStop),
	}
	if m.Identity != nil {
		f.Identity = m.Identity.String()
	}
	if !m.WorkspaceSync {
		f.WorkspaceSync = new(false)
	}
	if m.Image != domain.GoldenImage {
		f.Image = string(m.Image)
	}
	if !m.DefaultTools {
		f.DefaultTools = new(false)
	}
	for _, s := range m.Tools {
		switch {
		case s.Update:
			f.Tools = append(f.Tools, map[string]toolSettingsFile{s.Name.String(): {Version: s.Version, Update: true}})
		case s.Version == "":
			f.Tools = append(f.Tools, s.Name.String())
		default:
			f.Tools = append(f.Tools, map[string]string{s.Name.String(): s.Version})
		}
	}
	if p, ok := m.Egress.Proxy(); ok {
		f.Egress.Proxy = p.String()
	}
	for _, p := range m.HostAccess.Ports() {
		f.HostAccess = append(f.HostAccess, int(p.Number()))
	}
	for _, pf := range m.PortForwards {
		pff := portForwardFile{Guest: int(pf.Guest.Number()), LAN: pf.LAN}
		if pf.Host != pf.Guest {
			pff.Host = int(pf.Host.Number())
		}
		f.PortForwards = append(f.PortForwards, pff)
	}
	if !m.Locale.Language.FollowsHost() || !m.Locale.Timezone.FollowsHost() {
		f.Locale = &localeFile{Language: m.Locale.Language.String(), Timezone: m.Locale.Timezone.String()}
	}
	return f
}

// toolSettingsFile is a tool entry's settings, "codex: {version: x, update: true}".
type toolSettingsFile struct {
	Version string `yaml:"version,omitempty"`
	Update  bool   `yaml:"update,omitempty"`
}

// FormatIdentity renders an Identity as an identity.yaml document.
func FormatIdentity(id domain.Identity) ([]byte, error) {
	f := identityFile{
		APIVersion: APIVersion,
		Kind:       "Identity",
		Name:       id.Name.String(),
		LayerFile:  formatLayer(id.Layer),
	}
	if id.Git != (domain.GitConfig{}) {
		f.Git = &gitFile{UserName: id.Git.UserName, Email: id.Git.Email}
	}
	if id.SSH.HostAgent || len(id.SSH.Keys) > 0 {
		f.SSH = &sshFile{HostAgent: id.SSH.HostAgent}
		for _, k := range id.SSH.Keys {
			f.SSH.Keys = append(f.SSH.Keys, k.Slash())
		}
	}
	return encode(f)
}

func formatLayer(l domain.Layer) LayerFile {
	f := LayerFile{Env: maps.Clone(l.Env), Secrets: l.Secrets}
	for _, m := range l.Mounts {
		f.Mounts = append(f.Mounts, mountFile{Host: m.Host.Slash(), Target: m.Target.String(), Writable: m.Writable})
	}
	for _, s := range l.ProvisionScripts {
		f.ProvisionScripts = append(f.ProvisionScripts, scriptFile(s))
	}
	for _, s := range l.StartupScripts {
		f.StartupScripts = append(f.StartupScripts, scriptFile(s))
	}
	return f
}

// formatDuration writes whole hours or minutes as "2h" or "30m"; Never as "".
func formatDuration(d time.Duration) string {
	switch {
	case d == domain.Never:
		return ""
	case d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	case d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	default:
		return d.String()
	}
}

func encode(v any) ([]byte, error) {
	return yaml.MarshalWithOptions(v,
		yaml.Indent(2),
		yaml.IndentSequence(true),
		yaml.UseLiteralStyleIfMultiline(true),
	)
}
