// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"strings"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limayaml"
	"github.com/opencontainers/go-digest"

	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/egress"
)

// GuestUser is the default user inside every Machine (ADR-0009).
const GuestUser = "cago"

// Image is the disk image a Machine boots from.
type Image = domain.Image

// Spec is everything needed to describe a Machine to Lima. The app layer
// assembles it: the Machine's Locale must already be resolved (a language or
// time zone that follows the host is replaced by the host's actual value),
// because Lima cannot detect the host time zone on Windows.
type Spec struct {
	Machine   domain.Machine
	Combined  domain.Combined // the Machine combined with its Identity
	Agents    []domain.ResolvedAgent
	Tools     []domain.ResolvedTool // installed before the Provision Scripts (ADR-0014)
	Image     Image
	VMType    string // "qemu" or "vz"
	MountType string // e.g. "reverse-sshfs", "virtiofs"
	// SSHAgent gives the Machine its ssh-agent (served by the supervisor
	// at egress.AgentAddr) as SSH_AUTH_SOCK.
	SSHAgent bool
	// Synchronized is the Mount kept as a synchronized copy instead of
	// being mounted (ADR-0013), if any.
	Synchronized *domain.Mount
}

// agentSocket is where the Machine's processes reach their ssh-agent.
const agentSocket = "/run/cago/ssh-agent.sock"

// Translate renders spec as a lima.yaml document. Secrets are never written:
// lima.yaml is stored on disk and copied into the cloud-init image, so Secret
// values are injected at run time instead. Egress and Host Access are applied
// by the Supervisor's network stack, not here.
func Translate(spec Spec) ([]byte, error) {
	m := spec.Machine
	y := limatype.LimaYAML{
		VMType: new(spec.VMType),
		Arch:   new(spec.Image.Arch),
		Images: []limatype.Image{{File: limatype.File{
			Location: spec.Image.Location,
			Arch:     spec.Image.Arch,
			Digest:   digest.Digest(spec.Image.Digest),
		}}},
		CPUs:              new(m.Resources.CPUs),
		Memory:            new(m.Resources.Memory.String()),
		Disk:              new(m.Resources.Disk.String()),
		MountType:         new(spec.MountType),
		User:              limatype.User{Name: new(GuestUser), Home: new(domain.GuestHome)},
		Containerd:        limatype.Containerd{System: new(false), User: new(false)},
		PropagateProxyEnv: new(false),
	}
	if len(spec.Combined.Env) > 0 {
		y.Env = maps.Clone(spec.Combined.Env)
	}
	if spec.SSHAgent {
		if y.Env == nil {
			y.Env = map[string]string{}
		}
		y.Env["SSH_AUTH_SOCK"] = agentSocket
	}
	if tz := m.Locale.Timezone; !tz.FollowsHost() {
		y.TimeZone = new(tz.String())
	}
	for _, mt := range spec.Combined.Mounts {
		if spec.Synchronized != nil && mt.Target == spec.Synchronized.Target {
			continue
		}
		y.Mounts = append(y.Mounts, limatype.Mount{
			Location:   mt.Host.String(),
			MountPoint: new(mt.Target.String()),
			Writable:   new(mt.Writable),
		})
	}
	for _, pf := range m.PortForwards {
		rule := limatype.PortForward{GuestPort: int(pf.Guest.Number()), HostPort: int(pf.Host.Number())}
		if pf.LAN {
			rule.HostIP = net.IPv4zero
		}
		y.PortForwards = append(y.PortForwards, rule)
	}
	y.PortForwards = append(y.PortForwards, notForwarded()...)
	y.Provision = provisions(spec)
	return limayaml.Marshal(&y, false)
}

// notForwarded are the guest ports automatic forwarding leaves out: the
// privileged ports and the name services systemd-resolved listens on (mDNS
// 5353, LLMNR 5355). They are never the user's, and on the host they belong
// to the host's own services. They follow the Machine's Port Forwards, so an
// explicit forward of such a port still applies (Lima uses the first match).
func notForwarded() []limatype.PortForward {
	ignore := func(from, to int) limatype.PortForward {
		return limatype.PortForward{
			GuestIP:           net.IPv4zero,
			GuestIPMustBeZero: new(false), // any guest address, not only 0.0.0.0
			GuestPortRange:    [2]int{from, to},
			Proto:             limatype.ProtoAny,
			Ignore:            true,
		}
	}
	return []limatype.PortForward{ignore(1, 1023), ignore(5353, 5353), ignore(5355, 5355)}
}

// provisions orders the guest scripts: locale, user Provision Scripts, Agent
// installs (all once), then Startup Scripts and Agent updates (every boot).
func provisions(spec Spec) []limatype.Provision {
	var out []limatype.Provision
	if lang := spec.Machine.Locale.Language; !lang.FollowsHost() {
		out = append(out, once(limatype.ProvisionModeSystem, localeScript(lang)))
	}
	if spec.SSHAgent {
		out = append(out, once(limatype.ProvisionModeSystem, agentScript()))
	}
	for _, t := range spec.Tools {
		out = append(out, once(mode(domain.Script{AsRoot: t.Definition.AsRoot}), toolScript(t)))
	}
	for _, s := range spec.Combined.ProvisionScripts {
		out = append(out, once(mode(s), s.Content))
	}
	for _, a := range spec.Agents {
		out = append(out, once(limatype.ProvisionModeUser, a.Definition.Install))
	}
	for _, s := range spec.Combined.StartupScripts {
		out = append(out, everyBoot(mode(s), s.Content))
	}
	for _, a := range spec.Agents {
		if a.AutoUpdate && a.Definition.Update != "" {
			out = append(out, everyBoot(limatype.ProvisionModeUser, a.Definition.Update))
		}
	}
	return out
}

func mode(s domain.Script) limatype.ProvisionMode {
	if s.AsRoot {
		return limatype.ProvisionModeSystem
	}
	return limatype.ProvisionModeUser
}

// agentScript makes systemd listen on agentSocket and relay each connection
// to the supervisor's ssh-agent at egress.AgentAddr; systemd-socket-proxyd
// ships with systemd, so nothing has to be installed.
func agentScript() string {
	return `#!/bin/sh
set -eu
cat >/etc/systemd/system/cago-ssh-agent.socket <<'UNIT'
[Unit]
Description=Cago ssh-agent of the Machine (served on the host)

[Socket]
ListenStream=` + agentSocket + `
SocketUser=cago
SocketGroup=cago
SocketMode=0600
DirectoryMode=0755

[Install]
WantedBy=sockets.target
UNIT
cat >/etc/systemd/system/cago-ssh-agent.service <<'UNIT'
[Unit]
Description=Cago ssh-agent relay
Requires=cago-ssh-agent.socket

[Service]
ExecStart=/usr/lib/systemd/systemd-socket-proxyd ` + egress.AgentAddr + `
UNIT
systemctl daemon-reload
systemctl enable --now cago-ssh-agent.socket
`
}

// toolScript is a Tool's script with its version. A change of version changes
// the script, which then runs again (ADR-0014).
func toolScript(t domain.ResolvedTool) string {
	return "export VERSION='" + strings.ReplaceAll(t.Version, "'", `'\''`) + "'\n" + t.Definition.Script
}

// localeScript generates and selects the locale, installing CJK fonts when needed.
func localeScript(lang domain.Language) string {
	var b strings.Builder
	b.WriteString("set -eu\nexport DEBIAN_FRONTEND=noninteractive\n")
	fmt.Fprintf(&b, "sed -i 's/^# *\\(%s UTF-8\\)/\\1/' /etc/locale.gen\n", lang)
	b.WriteString("locale-gen\n")
	fmt.Fprintf(&b, "update-locale LANG=%s\n", lang)
	if lang.NeedsCJKFonts() {
		// The Golden Image has them (the cjk-fonts Tool).
		b.WriteString("dpkg -s fonts-noto-cjk >/dev/null 2>&1 || { apt-get update; apt-get install -y fonts-noto-cjk; }\n")
	}
	return b.String()
}

// everyBoot wraps a user script so Lima's templating and YAML quoting never
// touch it: the content travels base64-encoded and runs from a temporary file,
// honouring its own #! line (bash otherwise).
func everyBoot(m limatype.ProvisionMode, content string) limatype.Provision {
	return limatype.Provision{Mode: m, Script: new(wrapper(content, ""))}
}

// once is everyBoot guarded by a marker named after the script's content, so a
// Provision Script runs once per Machine (Lima may run provisioning on every boot)
// and runs again only if its content changes.
func once(m limatype.ProvisionMode, content string) limatype.Provision {
	sum := sha256.Sum256([]byte(content))
	dir := `"$HOME/.local/state/cago-provisioned"`
	if m == limatype.ProvisionModeSystem {
		dir = "/var/lib/cago-provisioned"
	}
	return limatype.Provision{Mode: m, Script: new(wrapper(content, dir+"/"+hex.EncodeToString(sum[:8])))}
}

func wrapper(content, marker string) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\nset -eu -o pipefail\n")
	if marker != "" {
		fmt.Fprintf(&b, "marker=%s\n[ -e \"$marker\" ] && exit 0\n", marker)
	}
	b.WriteString("script=$(mktemp)\ntrap 'rm -f \"$script\"' EXIT\n")
	fmt.Fprintf(&b, "echo '%s' | base64 -d >\"$script\"\n", base64.StdEncoding.EncodeToString([]byte(content)))
	b.WriteString("chmod +x \"$script\"\n")
	b.WriteString("if head -c2 \"$script\" | grep -q '^#!'; then \"$script\"; else bash \"$script\"; fi\n")
	if marker != "" {
		b.WriteString("mkdir -p \"$(dirname \"$marker\")\"\ntouch \"$marker\"\n")
	}
	return b.String()
}
