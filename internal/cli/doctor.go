// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
)

// checkArgs lists, for each Host Check reason this CLI knows, the details
// its message takes in order. Its message key is "check." + reason. The
// reasons are domain.HostCheckReason's, which the CLI cannot import (it talks
// to cagod only over the API); TestDoctor_DescribesEveryReason keeps the two
// in step.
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

// doctorCmd shows the Host Checks; it fails if any check failed.
func (c *cmdCtx) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that this host can run machines, and how to fix what it lacks",
		Args:  args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				resp, err := client.CheckHost(c.ctx, &cagov1.CheckHostRequest{})
				if err != nil {
					return err
				}
				c.showChecks(resp.GetChecks())
				return nil
			})
		},
	}
}

func (c *cmdCtx) showChecks(checks []*cagov1.HostCheck) {
	if len(checks) == 0 {
		c.say("doctor.nothing")
		return
	}
	failed, warned := 0, 0
	for _, check := range checks {
		switch check.GetStatus() {
		case cagov1.HostCheckStatus_HOST_CHECK_STATUS_FAIL:
			failed++
		case cagov1.HostCheckStatus_HOST_CHECK_STATUS_WARN:
			warned++
		}
		c.printf(c.env.Stdout, "[%s] %s\n", c.checkStatus(check.GetStatus()),
			c.p.T("doctor.line", c.checkName(check.GetName()), c.checkMessage(check)))
		if len(check.GetFix()) > 0 {
			c.printf(c.env.Stdout, "    %s\n", c.p.T("doctor.fix"))
			for _, f := range check.GetFix() {
				c.printf(c.env.Stdout, "      %s\n", c.p.T("doctor.line", f.GetLabel(), f.GetCommand()))
			}
		}
	}
	c.printf(c.env.Stdout, "\n")
	switch {
	case failed > 0:
		c.say("doctor.failed", failed)
		c.code = exitError
	case warned > 0:
		c.say("doctor.warned")
	default:
		c.say("doctor.passed")
	}
}

func (c *cmdCtx) checkStatus(s cagov1.HostCheckStatus) string {
	switch s {
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_PASS:
		return c.p.T("check.pass")
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_WARN:
		return c.p.T("check.warn")
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_FAIL:
		return c.p.T("check.fail")
	default:
		return c.p.T("status.unknown")
	}
}

// checkName is the check's display name, its code if this CLI does not know it.
func (c *cmdCtx) checkName(name string) string {
	if title := c.p.Raw("check.name." + name); title != "" {
		return title
	}
	return name
}

// checkMessage describes the outcome. A reason this CLI does not know (from
// a newer cagod) is shown as is, with its details.
func (c *cmdCtx) checkMessage(check *cagov1.HostCheck) string {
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
	return c.p.T("check."+check.GetReason(), a...)
}
