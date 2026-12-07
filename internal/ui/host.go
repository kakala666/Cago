// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// HostCheckStatus is how a Host Check came out.
type HostCheckStatus string

// The outcomes of a Host Check: a failure keeps Machines from running; a
// warning does not, but something may not work as well as it could.
const (
	HostCheckPassed  HostCheckStatus = "pass"
	HostCheckWarning HostCheckStatus = "warn"
	HostCheckFailed  HostCheckStatus = "fail"
	// HostCheckUnknown: an outcome this UI does not know, from a newer cagod.
	HostCheckUnknown HostCheckStatus = "unknown"
)

// HostCheck is one Host Check, as `cago doctor` shows it: its texts come
// from internal/i18n, as the CLI's do.
type HostCheck struct {
	// Name is the code of what was checked, e.g. "qemu".
	Name string `json:"name"`
	// Title is its display name, localized.
	Title  string          `json:"title"`
	Status HostCheckStatus `json:"status"`
	// Message describes the outcome, localized.
	Message string `json:"message"`
	// Fixes are commands that fix a warning or failure, for the user to
	// pick the one for their system.
	Fixes []HostFix `json:"fixes"`
}

// HostFix is a command that fixes a Host Check, and where it applies
// (e.g. "Debian, Ubuntu"). Neither is translated.
type HostFix struct {
	Label   string `json:"label"`
	Command string `json:"command"`
}

// HostCheckService serves the Host Checks.
type HostCheckService struct {
	b *Backend
}

// NewHostCheckService returns the Host Check service on b.
func NewHostCheckService(b *Backend) *HostCheckService { return &HostCheckService{b: b} }

// Check runs the Host Checks, in cagod's order.
func (s *HostCheckService) Check(ctx context.Context) ([]HostCheck, error) {
	c, err := s.b.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.CheckHost(ctx, &cagov1.CheckHostRequest{})
	if err != nil {
		return nil, s.b.uiError(err)
	}
	checks := make([]HostCheck, 0, len(resp.GetChecks()))
	for _, check := range resp.GetChecks() {
		fixes := make([]HostFix, 0, len(check.GetFix()))
		for _, f := range check.GetFix() {
			fixes = append(fixes, HostFix{Label: f.GetLabel(), Command: f.GetCommand()})
		}
		checks = append(checks, HostCheck{
			Name:    check.GetName(),
			Title:   reason.CheckName(s.b.printer(), check.GetName()),
			Status:  hostCheckStatus(check.GetStatus()),
			Message: reason.CheckMessage(s.b.printer(), check),
			Fixes:   fixes,
		})
	}
	return checks, nil
}

func hostCheckStatus(s cagov1.HostCheckStatus) HostCheckStatus {
	switch s {
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_PASS:
		return HostCheckPassed
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_WARN:
		return HostCheckWarning
	case cagov1.HostCheckStatus_HOST_CHECK_STATUS_FAIL:
		return HostCheckFailed
	default:
		return HostCheckUnknown
	}
}
