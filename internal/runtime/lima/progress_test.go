// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"testing"

	"github.com/lima-vm/lima/v2/pkg/hostagent/events"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/mountsync"
)

const mib = 1 << 20

// recorder collects what a StartProgress reports.
func recorder() (p *StartProgress, got *[]app.StartProgress) {
	got = new([]app.StartProgress)
	return NewStartProgress(func(step app.StartProgress) { *got = append(*got, step) }), got
}

// requirement is a host agent event about one of its startup requirements.
func requirement(step, total int, done bool) events.Event {
	return events.Event{Status: events.Status{RequirementProgress: &events.RequirementProgress{
		Step: step, Total: total, Description: "Requirement", Done: done,
	}}}
}

func TestStartProgress_AFirstStartGoesThroughEveryStage(t *testing.T) {
	t.Parallel()
	p, got := recorder()

	p.Downloaded(0, 300*mib)
	p.Downloaded(64*1024, 300*mib) // too little to report
	p.Downloaded(150*mib, 300*mib)
	p.Downloaded(300*mib, 300*mib)
	p.HostAgentEvent(requirement(1, 3, false)) // SSH
	p.HostAgentEvent(requirement(1, 3, true))
	p.HostAgentEvent(requirement(2, 3, false))
	p.HostAgentEvent(requirement(2, 3, true))
	p.HostAgentEvent(requirement(3, 3, false)) // the boot scripts, Provision Scripts included
	p.HostAgentEvent(requirement(3, 3, true))
	p.HostAgentEvent(events.Event{Status: events.Status{Running: true}})
	p.Synced(mountsync.Status{Mounts: []mountsync.MountStatus{{Guest: "/a"}, {Guest: "/b"}}})
	p.Synced(mountsync.Status{Mounts: []mountsync.MountStatus{
		{Guest: "/a", ReceivedFiles: 1, ExpectedFiles: 4}, {Guest: "/b", ReceivedFiles: 1, ExpectedFiles: 1},
	}})

	assert.DeepEqual(t, *got, []app.StartProgress{
		{Stage: app.StageDownloadingImage, Done: 0, Total: 300 * mib},
		{Stage: app.StageDownloadingImage, Done: 150 * mib, Total: 300 * mib},
		{Stage: app.StageDownloadingImage, Done: 300 * mib, Total: 300 * mib},
		{Stage: app.StageBooting},
		{Stage: app.StageProvisioning},
		{Stage: app.StageSyncing},
		{Stage: app.StageSyncing, Done: 2, Total: 5},
	})
}

func TestStartProgress_ALaterStartBootsRightAway(t *testing.T) {
	t.Parallel()
	p, got := recorder()

	p.HostAgentEvent(requirement(1, 2, false))
	p.HostAgentEvent(requirement(1, 2, true))
	p.HostAgentEvent(requirement(2, 2, false))
	p.HostAgentEvent(events.Event{Status: events.Status{Running: true}})

	assert.DeepEqual(t, *got, []app.StartProgress{
		{Stage: app.StageBooting},
		{Stage: app.StageProvisioning},
	})
}

// The host agent's events are watched in the background, which may outlast
// the start.
func TestStartProgress_ReportsNothingOnceStopped(t *testing.T) {
	t.Parallel()
	p, got := recorder()

	p.HostAgentEvent(requirement(1, 2, false))
	p.Stop()
	p.HostAgentEvent(requirement(2, 2, false))

	assert.DeepEqual(t, *got, []app.StartProgress{{Stage: app.StageBooting}})
}

func TestStartProgress_ADownloadOfUnknownSize(t *testing.T) {
	t.Parallel()
	p, got := recorder()

	p.Downloaded(0, -1)
	p.Downloaded(mib/2, -1)
	p.Downloaded(8*mib, -1)
	p.HostAgentEvent(requirement(1, 2, false))

	assert.DeepEqual(t, *got, []app.StartProgress{
		{Stage: app.StageDownloadingImage},
		{Stage: app.StageDownloadingImage, Done: 8 * mib},
		{Stage: app.StageBooting},
	})
}
