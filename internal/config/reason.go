// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/kakala666/cago/internal/domain"
)

// ProblemError is a problem of a configuration file that no domain value
// has, such as a proxy password written in it. Reason is its reason code.
type ProblemError struct {
	Reason   string
	Metadata map[string]string
	msg      string
}

func (e *ProblemError) Error() string { return e.msg }

// Reason returns the reason code of err, an invalid configuration or value,
// and the values its message needs (without the field, which FieldOf
// gives): what cagod's API reports, and what the desktop UI reports for a
// configuration it checks itself before sending it. code is "" for an
// error of no kind known here. The reason codes are listed in
// docs/ARCHITECTURE.md (§6, "错误的原因代码").
//
//nolint:gocyclo // a flat table of error types is the clearest form
func Reason(err error) (code string, metadata map[string]string) {
	input := func(s string) map[string]string { return map[string]string{"input": s} }
	switch {
	case is[*ProblemError](err):
		e := as[*ProblemError](err)
		return e.Reason, maps.Clone(e.Metadata)
	case is[*domain.MachineNameError](err):
		e := as[*domain.MachineNameError](err)
		return "machine-name/" + string(e.Reason), input(e.Input)
	case is[*domain.IdentityNameError](err):
		e := as[*domain.IdentityNameError](err)
		return "identity-name/" + string(e.Reason), input(e.Input)
	case is[*domain.SnapshotNameError](err):
		e := as[*domain.SnapshotNameError](err)
		return "snapshot-name/" + string(e.Reason), input(e.Input)
	case is[*domain.ToolNameError](err):
		return "tool-name", input(as[*domain.ToolNameError](err).Input)
	case is[*domain.TemplateNameError](err):
		return "template-name", input(as[*domain.TemplateNameError](err).Input)
	case is[*domain.ProxyError](err):
		// Never the input: it may hold a password.
		return "proxy/" + string(as[*domain.ProxyError](err).Reason), nil
	case is[*domain.EgressError](err):
		e := as[*domain.EgressError](err)
		return "egress/" + string(e.Reason), map[string]string{"mode": e.Input}
	case is[*domain.GuestPathError](err):
		e := as[*domain.GuestPathError](err)
		return "guest-path/" + string(e.Reason), input(e.Input)
	case is[*domain.HostPathError](err):
		e := as[*domain.HostPathError](err)
		return "host-path/" + string(e.Reason), input(e.Input)
	case is[*domain.MountConflictError](err):
		e := as[*domain.MountConflictError](err)
		md := map[string]string{"target": e.Target.String(), "other": e.Other.String(), "other-layer": string(e.OtherAt.Owner)}
		if e.OtherAt.Known() && e.OtherAt.Owner == e.At.Owner {
			md["other-field"] = fmt.Sprintf("mounts[%d]", e.OtherAt.Index)
		}
		if e.Identity != "" {
			md["identity"] = e.Identity
		}
		return "mount/" + string(e.Reason), md
	case is[*domain.SyncMountError](err):
		e := as[*domain.SyncMountError](err)
		md := map[string]string{"target": e.Target.String(), "layer": string(e.At.Owner)}
		if e.Identity != "" {
			md["identity"] = e.Identity
		}
		return "sync-mount", md
	case is[*domain.EnvNameError](err):
		return "env-name", map[string]string{"name": as[*domain.EnvNameError](err).Input}
	case is[*domain.EnvConflictError](err):
		e := as[*domain.EnvConflictError](err)
		md := map[string]string{"name": e.Name}
		if e.At.Known() {
			md["layer"] = string(e.At.Owner)
		}
		return "env-conflict", md
	case is[*domain.LocaleError](err):
		e := as[*domain.LocaleError](err)
		return "locale/" + e.What, input(e.Input)
	case is[*domain.SizeError](err):
		return "size", input(as[*domain.SizeError](err).Input)
	case is[*domain.PortError](err):
		return "port", input(strconv.Itoa(as[*domain.PortError](err).Input))
	case is[*domain.PortForwardConflictError](err):
		e := as[*domain.PortForwardConflictError](err)
		return "port-forward-conflict", map[string]string{
			"port": strconv.Itoa(int(e.HostPort.Number())), "other-field": fmt.Sprintf("portForwards[%d]", e.Other),
		}
	case is[*domain.ResourcesError](err):
		e := as[*domain.ResourcesError](err)
		switch {
		case e.Shrinks():
			return "resources/disk-shrink", map[string]string{"from": e.From.String(), "to": e.To.String()}
		case e.Resource != "":
			return "resources/" + e.Resource, map[string]string{"minimum": e.Minimum}
		}
		return "resources", nil
	case is[*domain.ToolDuplicateError](err):
		return "tool-duplicate", map[string]string{"tool": as[*domain.ToolDuplicateError](err).Tool}
	case is[*domain.IdleStopError](err):
		return "idle-stop", input(as[*domain.IdleStopError](err).Input)
	case is[*domain.UnknownToolError](err):
		return "unknown-tool", map[string]string{"tool": as[*domain.UnknownToolError](err).Name}
	case is[*domain.ToolVersionError](err):
		e := as[*domain.ToolVersionError](err)
		return "tool-version", map[string]string{"tool": e.Tool, "version": e.Version, "available": strings.Join(e.Available, ", ")}
	case is[*domain.ToolDefinitionError](err):
		e := as[*domain.ToolDefinitionError](err)
		return "tool-definition", map[string]string{"tool": e.Tool, "problem": e.Problem}
	case is[*domain.ToolUpdateError](err):
		return "tool-update", map[string]string{"tool": as[*domain.ToolUpdateError](err).Tool}
	case is[*domain.ImageKindError](err):
		return "image", input(as[*domain.ImageKindError](err).Input)
	case is[*domain.ImageMirrorError](err):
		return "image-mirror", map[string]string{"mirror": as[*domain.ImageMirrorError](err).Input}
	case is[*domain.ControlCharError](err):
		return "control-char", nil
	case is[*HeaderError](err):
		e := as[*HeaderError](err)
		return "config-header", map[string]string{"apiVersion": e.APIVersion, "kind": e.Kind, "want-kind": e.WantKind}
	case errors.Is(err, ErrSyntax):
		return "config-syntax", nil
	}
	return "", nil
}

func is[E error](err error) bool {
	_, ok := errors.AsType[E](err)
	return ok
}

func as[E error](err error) E {
	e, _ := errors.AsType[E](err)
	return e
}
