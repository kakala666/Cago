// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"github.com/spf13/cobra"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n/reason"
)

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
			c.p.T("doctor.line", reason.CheckName(c.p, check.GetName()), reason.CheckMessage(c.p, check)))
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
