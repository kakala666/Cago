// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package reason turns cagod's reason codes into localized text, for the CLI
// and the desktop UI alike: the texts live once, in internal/i18n
// (docs/ARCHITECTURE.md §9).
package reason

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n"
)

// Code returns the reason code of an API error, and the path of the
// configuration field it is about; each "" if it has none.
func Code(err error) (code, field string) {
	info := errorInfo(err)
	return info.GetReason(), info.GetMetadata()["field"]
}

func errorInfo(err error) *errdetails.ErrorInfo {
	st, ok := status.FromError(err)
	if !ok {
		return nil
	}
	var info *errdetails.ErrorInfo
	for _, d := range st.Details() {
		if i, ok := d.(*errdetails.ErrorInfo); ok {
			info = i
		}
	}
	return info
}

// Describe turns an API error into a message in p's language, using the
// ErrorInfo reason code and, where helpful, the subject the user named. A
// message about a field of a configuration starts with the field's path,
// as the CLI shows it.
func Describe(p i18n.Printer, err error, subject string) string {
	return describe(p, err, subject, true)
}

// Message is Describe without the field's path, for a client that shows
// the message at the field.
func Message(p i18n.Printer, err error, subject string) string {
	return describe(p, err, subject, false)
}

func describe(p i18n.Printer, err error, subject string, withField bool) string {
	if se, ok := errors.AsType[*client.StartError](err); ok {
		switch se.Failure {
		case client.StartFailed:
			return p.T("error.cagod-start", se.Err, se.Log)
		case client.StartExited:
			return p.T("error.cagod-exited", se.Err, se.Log)
		default:
			return p.T("error.cagod-timeout", se.Timeout, se.Log)
		}
	}
	st, ok := status.FromError(err)
	if !ok {
		return p.T("error.generic", err.Error())
	}
	if st.Code() == codes.Unavailable {
		return p.T("error.cagod-unavailable")
	}
	info := errorInfo(err)
	if info == nil {
		return p.T("error.generic", st.Message())
	}
	meta := info.GetMetadata()
	if text := Text(p, info.GetReason(), meta, st.Message(), subject); text != "" {
		if field := meta["field"]; withField && field != "" && info.GetReason() != "yaml-exclusive" {
			return p.T("error.at", field, text)
		}
		return text
	}
	if st.Code() == codes.InvalidArgument {
		return p.T("error.invalid-config", st.Message())
	}
	return p.T("error.generic", st.Message())
}

// reasonArgs lists, for each reason code whose message is "error." + code,
// the metadata the message takes in order. A missing "input" is the
// subject, as from a cagod that did not send it.
var reasonArgs = map[string][]string{
	"tool-name":                    {"input"},
	"template-name":                {"input"},
	"yaml-exclusive":               {"field"},
	"env-name":                     {"name"},
	"env-conflict":                 {"name"},
	"proxy/empty":                  nil,
	"proxy/malformed":              nil,
	"proxy/unsupported-scheme":     nil,
	"proxy/missing-host":           nil,
	"proxy/invalid-host":           nil,
	"proxy/missing-port":           nil,
	"proxy/invalid-port":           nil,
	"proxy/unexpected-path":        nil,
	"proxy/password-in-file":       nil,
	"egress/unknown-mode":          {"mode"},
	"egress/proxy-not-allowed":     {"mode"},
	"egress/proxy-required":        nil,
	"guest-path/empty":             nil,
	"guest-path/not-absolute":      {"input"},
	"guest-path/unsupported-tilde": {"input"},
	"guest-path/root":              {"input"},
	"host-path/empty":              nil,
	"host-path/not-absolute":       {"input"},
	"host-path/unsupported":        {"input"},
	"mount/duplicate":              {"target"},
	"locale/language":              {"input"},
	"locale/timezone":              {"input"},
	"size":                         {"input"},
	"port":                         {"input"},
	"port-forward-conflict":        {"port"},
	"resources/cpus":               {"minimum"},
	"resources/memory":             {"minimum"},
	"resources/disk":               {"minimum"},
	"resources/disk-shrink":        {"from", "to"},
	"tool-duplicate":               {"tool"},
	"tool-entry":                   nil,
	"idle-stop":                    {"input"},
	"unknown-tool":                 {"tool"},
	"tool-update":                  {"tool"},
	"tool-definition":              {"tool", "problem"},
	"image":                        {"input"},
	"control-char":                 nil,
	"description":                  nil,
	"ssh-exclusive":                nil,
	"read-only-mount":              {"target", "machine"},
	"not-running":                  {"machine"},
	"machine-unreachable":          {"machine", "error"},
	"host-key-mismatch":            {"machine", "presented", "pinned"},
	"session-lost":                 {"machine"},
	"offline-tools":                {"machine", "tools"},
	"no-proxy-user":                {"machine"},
	"identity-in-use":              {"identity", "machines"},
	"machines-running":             {"machines"},
	"image-mirror":                 {"mirror"},
	"storage-change":               {"storage"},
	"storage-same":                 {"storage"},
	"storage-inside":               {"target", "storage"},
	"storage-occupied":             {"occupied"},
	"storage-read-only":            {"target"},
	"storage-no-space":             {"needed", "target", "free"},
	"missing-secret":               {"name", "origin", "owner"},
	"insufficient-memory":          {"machine", "needed", "available"},
	"snapshot-note":                {"snapshot", "machine"},
	"snapshot-name-shared":         {"machine", "count", "snapshot", "ids"},
}

// special are the reason codes with a message of their own that Text
// builds otherwise.
var special = []string{
	"not-found", "already-exists", "machine-state", "host-check", "secret-store", "config-changed",
	"config-syntax", "config-header", "mount/overlapping", "sync-mount", "tool-version",
}

// nameKinds are the kinds of names whose reason codes are "<kind>-name/<why>".
var nameKinds = []string{"machine", "identity", "snapshot"}

// Known reports whether code, a reason code, has a message of its own here.
// A code that has not falls back to a general one with the error's own
// (English) text.
func Known(code string) bool {
	if _, ok := reasonArgs[code]; ok || slices.Contains(special, code) {
		return true
	}
	kind, why, ok := strings.Cut(code, "-name/")
	return ok && slices.Contains(nameKinds, kind) &&
		(why == "reserved" || slices.Contains([]string{"empty", "invalid-char", "must-start-with-letter", "ends-with-hyphen", "too-long"}, why))
}

// Text is the message of the reason code with its metadata in p's
// language; "" if the code has no message of its own here. message is the
// error's own text and subject what the user named, if anything. The
// metadata are only ever arguments of a message, never part of its
// format.
//
//nolint:gocyclo // a flat table of reason codes is the clearest form
func Text(p i18n.Printer, code string, meta map[string]string, message, subject string) string {
	arg := func(name string) any {
		if v, ok := meta[name]; ok || name != "input" {
			return v
		}
		return subject
	}
	if !Known(code) {
		return ""
	}
	if names, ok := reasonArgs[code]; ok {
		a := make([]any, len(names))
		for i, n := range names {
			a[i] = arg(n)
		}
		return p.T("error."+code, a...)
	}
	if kind, why, ok := strings.Cut(code, "-name/"); ok {
		if why == "reserved" {
			return p.T("error.reserved", arg("input"))
		}
		return p.T("error.name/"+why, p.T("name.kind."+kind), arg("input"))
	}
	switch code {
	case "not-found":
		switch {
		case meta["identity"] != "":
			return p.T("error.unknown-identity", meta["identity"])
		case meta["name"] != "" && p.Raw("error.not-found."+meta["kind"]) != "":
			return p.T("error.not-found."+meta["kind"], meta["name"])
		case meta["field"] == "identity", subject == "":
			// From a cagod that did not name the Identity, or of nothing named.
			return p.T("error.generic", message)
		}
		return p.T("error.not-found", subject)
	case "already-exists":
		if subject == "" {
			return p.T("error.generic", message)
		}
		return p.T("error.already-exists", subject)
	case "machine-state":
		if key := "error.machine-state." + meta["status"]; p.Raw(key) != "" {
			return p.T(key, meta["machine"])
		}
		return p.T("error.machine-state", meta["machine"])
	case "host-check", "secret-store":
		details := maps.Clone(meta)
		delete(details, "check")
		delete(details, "check-reason")
		check := &cagov1.HostCheck{Name: meta["check"], Reason: meta["check-reason"], Details: details}
		return p.T("error."+code, CheckName(p, check.GetName()), CheckMessage(p, check))
	case "config-changed":
		if meta["kind"] == "settings" {
			return p.T("error.settings-changed")
		}
		return p.T("error.config-changed", meta["name"])
	case "config-syntax":
		return p.T("error.config-syntax", strings.TrimPrefix(message, "invalid configuration file: "))
	case "config-header":
		if meta["apiVersion"] != "cago/v1" {
			return p.T("error.config-api-version", meta["apiVersion"])
		}
		return p.T("error.config-kind", meta["kind"], meta["want-kind"])
	case "mount/overlapping":
		if meta["other-layer"] == "identity" && meta["identity"] != "" {
			return p.T("error.mount/overlapping-identity", meta["target"], meta["other"], meta["identity"])
		}
		return p.T("error.mount/overlapping", meta["target"], meta["other"])
	case "sync-mount":
		if meta["identity"] != "" {
			return p.T("error.sync-mount-identity", meta["target"], meta["identity"])
		}
		return p.T("error.sync-mount", meta["target"])
	case "tool-version":
		if meta["available"] == "" {
			return p.T("error.tool-version-none", meta["tool"])
		}
		return p.T("error.tool-version", meta["tool"], meta["version"], meta["available"])
	}
	return ""
}

// checkArgs lists, for each Host Check reason known here, the details its
// message takes in order. Its message key is "check." + reason. The reasons
// are domain.HostCheckReason's, which clients cannot import (they talk to
// cagod only over the API); the CLI's TestDoctor_DescribesEveryReason keeps
// the two in step.
var checkArgs = map[string][]string{
	// Windows
	"whpx/ok":            nil,
	"whpx/not-enabled":   nil,
	"whpx/no-hypervisor": nil,
	"whpx/unknown":       {"error"},

	// Where Cago brings its own QEMU (Windows)
	"cagos-qemu/ok":         {"dir"},
	"cagos-qemu/missing":    {"dir"},
	"cagos-qemu/incomplete": {"dir", "missing"},

	// Linux
	"qemu/ok":                       {"binary", "version"},
	"qemu/missing":                  {"binary"},
	"qemu/too-old":                  {"binary", "version", "minimum"},
	"qemu/unknown-version":          {"binary", "minimum"},
	"kvm/ok":                        nil,
	"kvm/no-access":                 nil,
	"kvm/missing":                   nil,
	"kvm/error":                     {"error"},
	"virtiofsd/ok":                  nil,
	"virtiofsd/apparmor":            {"error"},
	"virtiofsd/sandbox":             {"error"},
	"virtiofsd/missing":             {"error"},
	"secret-service/ok":             nil,
	"secret-service/no-session-bus": {"error"},
	"secret-service/missing":        nil,
	"ping/ok":                       nil,
	"ping/not-permitted":            {"range"},
	"ping/unknown":                  {"error"},
}

// ProxyPasswordLeft says that the settings of the Machine named machine
// were saved, but its old proxy password could not be removed, why (pr,
// as cagod described it), and how to remove it by hand.
func ProxyPasswordLeft(p i18n.Printer, machine string, pr *cagov1.Problem) string {
	why := Text(p, pr.GetReason(), pr.GetMetadata(), pr.GetMessage(), machine)
	if why == "" {
		why = pr.GetMessage()
	}
	return p.T("warning.proxy-password-left", machine, why)
}

// CheckName is a Host Check's display name, its code if it is not known here.
func CheckName(p i18n.Printer, name string) string {
	if title := p.Raw("check.name." + name); title != "" {
		return title
	}
	return name
}

// CheckMessage describes a Host Check's outcome. A reason not known here
// (from a newer cagod) is shown as is, with its details.
func CheckMessage(p i18n.Printer, check *cagov1.HostCheck) string {
	details := check.GetDetails()
	names, known := checkArgs[check.GetReason()]
	if !known {
		var pairs []string
		for _, k := range slices.Sorted(maps.Keys(details)) {
			pairs = append(pairs, k+"="+details[k])
		}
		if len(pairs) == 0 {
			return check.GetReason()
		}
		return check.GetReason() + " (" + strings.Join(pairs, ", ") + ")"
	}
	a := make([]any, len(names))
	for i, n := range names {
		a[i] = details[n]
	}
	return p.T("check."+check.GetReason(), a...)
}
