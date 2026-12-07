// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
)

func sprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

// describe turns an API error into a localized message, using the ErrorInfo
// reason code and, where helpful, the subject the user named.
func (c *cmdCtx) describe(err error, subject string) string {
	if se, ok := errors.AsType[*client.StartError](err); ok {
		switch se.Failure {
		case client.StartFailed:
			return c.p.T("error.cagod-start", se.Err, se.Log)
		case client.StartExited:
			return c.p.T("error.cagod-exited", se.Err, se.Log)
		default:
			return c.p.T("error.cagod-timeout", se.Timeout, se.Log)
		}
	}
	st, ok := status.FromError(err)
	if !ok {
		return c.p.T("error.generic", err.Error())
	}
	if st.Code() == codes.Unavailable {
		return c.p.T("error.cagod-unavailable")
	}
	var info *errdetails.ErrorInfo
	for _, d := range st.Details() {
		if i, ok := d.(*errdetails.ErrorInfo); ok {
			info = i
		}
	}
	if info == nil {
		return c.p.T("error.generic", st.Message())
	}
	meta := info.GetMetadata()
	reason := info.GetReason()
	switch {
	case reason == "not-found" && subject != "":
		return c.p.T("error.not-found", subject)
	case reason == "already-exists" && subject != "":
		return c.p.T("error.already-exists", subject)
	case strings.HasSuffix(reason, "/reserved"):
		return c.p.T("error.reserved", subject)
	case strings.HasSuffix(reason, "-name") || strings.Contains(reason, "-name/"):
		return c.p.T("error.invalid-name", subject)
	case reason == "machine-state":
		return c.p.T("error.machine-state", meta["machine"], c.p.T("status."+meta["status"]))
	case reason == "missing-secret":
		return c.p.T("error.missing-secret", meta["name"], meta["origin"], meta["owner"])
	case reason == "insufficient-memory":
		return c.p.T("error.insufficient-memory", meta["machine"], meta["needed"], meta["available"])
	case reason == "host-check" || reason == "secret-store":
		details := maps.Clone(meta)
		delete(details, "check")
		delete(details, "check-reason")
		check := &cagov1.HostCheck{Name: meta["check"], Reason: meta["check-reason"], Details: details}
		return c.p.T("error."+reason, c.checkName(check.GetName()), c.checkMessage(check))
	case reason == "read-only-mount":
		return c.p.T("error.read-only-mount", meta["target"], meta["machine"])
	case reason == "not-running":
		return c.p.T("error.not-running", meta["machine"])
	case reason == "offline-tools":
		return c.p.T("error.offline-tools", meta["machine"], meta["tools"])
	case reason == "no-proxy-user":
		return c.p.T("error.no-proxy-user", meta["machine"])
	case reason == "identity-in-use":
		return c.p.T("error.identity-in-use", meta["identity"], meta["machines"])
	case reason == "machines-running":
		return c.p.T("error.machines-running", meta["machines"])
	case st.Code() == codes.InvalidArgument:
		return c.p.T("error.invalid-config", st.Message())
	default:
		return c.p.T("error.generic", st.Message())
	}
}
