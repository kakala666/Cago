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
	st, ok := status.FromError(err)
	if !ok {
		return "", ""
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			code, field = info.GetReason(), info.GetMetadata()["field"]
		}
	}
	return code, field
}

// Describe turns an API error into a message in p's language, using the
// ErrorInfo reason code and, where helpful, the subject the user named.
func Describe(p i18n.Printer, err error, subject string) string {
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
	var info *errdetails.ErrorInfo
	for _, d := range st.Details() {
		if i, ok := d.(*errdetails.ErrorInfo); ok {
			info = i
		}
	}
	if info == nil {
		return p.T("error.generic", st.Message())
	}
	meta := info.GetMetadata()
	reason := info.GetReason()
	switch {
	case reason == "not-found" && subject != "":
		return p.T("error.not-found", subject)
	case reason == "already-exists" && subject != "":
		return p.T("error.already-exists", subject)
	case strings.HasSuffix(reason, "/reserved"):
		return p.T("error.reserved", subject)
	case strings.HasSuffix(reason, "-name") || strings.Contains(reason, "-name/"):
		return p.T("error.invalid-name", subject)
	case reason == "machine-state":
		return p.T("error.machine-state", meta["machine"], p.T("status."+meta["status"]))
	case reason == "missing-secret":
		return p.T("error.missing-secret", meta["name"], meta["origin"], meta["owner"])
	case reason == "insufficient-memory":
		return p.T("error.insufficient-memory", meta["machine"], meta["needed"], meta["available"])
	case reason == "host-check" || reason == "secret-store":
		details := maps.Clone(meta)
		delete(details, "check")
		delete(details, "check-reason")
		check := &cagov1.HostCheck{Name: meta["check"], Reason: meta["check-reason"], Details: details}
		return p.T("error."+reason, CheckName(p, check.GetName()), CheckMessage(p, check))
	case reason == "read-only-mount":
		return p.T("error.read-only-mount", meta["target"], meta["machine"])
	case reason == "not-running":
		return p.T("error.not-running", meta["machine"])
	case reason == "offline-tools":
		return p.T("error.offline-tools", meta["machine"], meta["tools"])
	case reason == "no-proxy-user":
		return p.T("error.no-proxy-user", meta["machine"])
	case reason == "identity-in-use":
		return p.T("error.identity-in-use", meta["identity"], meta["machines"])
	case reason == "machines-running":
		return p.T("error.machines-running", meta["machines"])
	case reason == "image-mirror":
		return p.T("error.image-mirror", meta["mirror"])
	case reason == "storage-change":
		return p.T("error.storage-change", meta["storage"])
	case reason == "config-changed" && meta["kind"] == "settings":
		return p.T("error.settings-changed")
	case reason == "config-changed":
		return p.T("error.config-changed", meta["name"])
	case st.Code() == codes.InvalidArgument:
		return p.T("error.invalid-config", st.Message())
	default:
		return p.T("error.generic", st.Message())
	}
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
