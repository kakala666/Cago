// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"sync"

	"github.com/lima-vm/lima/v2/pkg/hostagent/events"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/mountsync"
)

// stageOrder ranks the start stages: a start never goes back to an earlier one.
var stageOrder = map[app.StartStage]int{
	app.StageDownloadingImage: 1,
	app.StageBooting:          2,
	app.StageProvisioning:     3,
	app.StageSyncing:          4,
}

// StartProgress turns what Lima and the sync report while a Machine starts
// into the app's start stages, and passes each change on:
//
//   - Lima's image download is downloading the image; once it completes, the
//     Machine boots;
//   - any event of the host agent means the Machine is booting;
//   - the host agent's last startup requirement waits for the boot scripts,
//     which run the Provision Scripts;
//   - the first sync counts the files of every synced Mount.
//
// A download reports only every percent (every few MiB if its size is
// unknown). It is safe for concurrent use.
type StartProgress struct {
	report func(app.StartProgress)

	mu      sync.Mutex
	last    app.StartProgress
	any     bool // anything reported yet
	stopped bool
}

// NewStartProgress returns a StartProgress that reports to report.
func NewStartProgress(report func(app.StartProgress)) *StartProgress {
	return &StartProgress{report: report}
}

// unknownSizeStep is how far a download of unknown size goes between reports.
const unknownSizeStep = 4 << 20

// Downloaded reports Lima's image download: done bytes of total, which is
// negative when unknown.
func (p *StartProgress) Downloaded(done, total int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	total = max(total, 0)
	if p.last.Stage == app.StageDownloadingImage && (total == 0 || done < total) {
		step := int64(unknownSizeStep)
		if total > 0 {
			step = max(total/100, 1<<20)
		}
		if done-p.last.Done < step {
			return
		}
	}
	p.move(app.StartProgress{Stage: app.StageDownloadingImage, Done: done, Total: total})
	if total > 0 && done >= total {
		p.move(app.StartProgress{Stage: app.StageBooting})
	}
}

// HostAgentEvent reports an event of the Machine's host agent.
func (p *StartProgress) HostAgentEvent(ev events.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.move(app.StartProgress{Stage: app.StageBooting})
	if r := ev.Status.RequirementProgress; r != nil && r.Step == r.Total && !r.Done && !r.Failed {
		p.move(app.StartProgress{Stage: app.StageProvisioning})
	}
}

// Synced reports the status of the first sync.
func (p *StartProgress) Synced(s mountsync.Status) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next := app.StartProgress{Stage: app.StageSyncing}
	for _, m := range s.Mounts {
		next.Done += int64(m.ReceivedFiles)  //nolint:gosec // file counts fit
		next.Total += int64(m.ExpectedFiles) //nolint:gosec // file counts fit
	}
	p.move(next)
}

// Stop ends the reports: the start has returned.
func (p *StartProgress) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
}

// move reports next unless it is what was reported last or an earlier stage.
func (p *StartProgress) move(next app.StartProgress) {
	if p.stopped || p.any && (next == p.last || stageOrder[next.Stage] < stageOrder[p.last.Stage]) {
		return
	}
	p.last, p.any = next, true
	p.report(next)
}
