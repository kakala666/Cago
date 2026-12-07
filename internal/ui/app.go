// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"

	"github.com/kakala666/cago/internal/client"
)

// AppInfo is what the frontend needs before it shows anything.
type AppInfo struct {
	// Lang is the UI's language, "zh" or "en", decided by the Go side
	// (docs/ARCHITECTURE.md §9).
	Lang string `json:"lang"`
	// Version is the UI's version.
	Version string `json:"version"`
}

// CagodStatus is how connecting to cagod ended.
type CagodStatus struct {
	// Ready is set when cagod answers.
	Ready bool `json:"ready"`
	// Problem says, localized, why there is no cagod to talk to.
	Problem string `json:"problem,omitempty"`
	// Log is cagod's log, when starting cagod failed.
	Log string `json:"log,omitempty"`
	// Mismatch is set when the running cagod is of another version than
	// the UI.
	Mismatch *VersionMismatch `json:"mismatch,omitempty"`
	// Reconnecting is set while the connection to cagod is broken and the
	// UI keeps trying to reconnect; a CagodConnectionEvent tells when this
	// changes.
	Reconnecting bool `json:"reconnecting,omitempty"`
}

// VersionMismatch is a running cagod of another version than the UI, as
// after an upgrade while the old cagod keeps running. Stopping the process
// recorded in PIDFile restarts it.
type VersionMismatch struct {
	UI      string `json:"ui"`
	Cagod   string `json:"cagod"`
	PIDFile string `json:"pidFile,omitempty"`
}

// AppService serves what concerns the UI as a whole.
type AppService struct {
	b       *Backend
	version string
}

// NewAppService returns the app service on b, for a UI of version.
func NewAppService(b *Backend, version string) *AppService {
	return &AppService{b: b, version: version}
}

// Info returns the UI's language and version.
func (s *AppService) Info() AppInfo {
	return AppInfo{Lang: string(s.b.printer().Lang()), Version: s.version}
}

// Cagod waits until connecting to cagod has ended, starting it if needed,
// and reports how.
func (s *AppService) Cagod(ctx context.Context) (CagodStatus, error) {
	if err := s.b.wait(ctx); err != nil {
		return CagodStatus{}, s.b.uiError(err)
	}
	if s.b.err != nil {
		st := CagodStatus{Problem: s.b.uiError(s.b.err).Message}
		if se, ok := errors.AsType[*client.StartError](s.b.err); ok {
			st.Log = se.Log
		}
		return st, nil
	}
	st := CagodStatus{Ready: true, Reconnecting: s.b.reconnecting.Load()}
	if m := s.b.conn.Mismatch; m != nil {
		st.Mismatch = &VersionMismatch{UI: m.Version, Cagod: m.Cagod, PIDFile: m.PIDFile}
	}
	return st, nil
}
