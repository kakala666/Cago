// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/lima-vm/lima/v2/pkg/hostagent/events"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/limatype/filenames"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
)

// Ports lists the running Machine's Port Forwards from its host agent's
// event log, which the host agent writes anew at each start.
func (r *Runtime) Ports(ctx context.Context, name domain.MachineName) ([]app.PortStatus, error) {
	inst, err := r.inspect(ctx, name)
	if err != nil || inst == nil || inst.Status != limatype.StatusRunning {
		return nil, err
	}
	f, err := os.Open(filepath.Join(inst.Dir, filenames.HostAgentStdoutLog))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return portsFromEvents(f), nil
}

// portsFromEvents replays the port-forward events of a host agent's event
// log. A port is listed from "forwarding" (or "failed") until "stopping";
// lines that are not events are skipped.
func portsFromEvents(r io.Reader) []app.PortStatus {
	type key struct{ protocol, guest string }
	ports := map[key]app.PortStatus{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var ev events.Event
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Status.PortForward == nil {
			continue
		}
		pf := ev.Status.PortForward
		k := key{pf.Protocol, pf.GuestAddr}
		switch pf.Type {
		case events.PortForwardEventForwarding:
			ports[k] = app.PortStatus{Protocol: pf.Protocol, Guest: pf.GuestAddr, Host: pf.HostAddr}
		case events.PortForwardEventFailed:
			ports[k] = app.PortStatus{Protocol: pf.Protocol, Guest: pf.GuestAddr, Host: pf.HostAddr, Error: pf.Error}
		case events.PortForwardEventStopping:
			delete(ports, k)
		}
	}
	list := make([]app.PortStatus, 0, len(ports))
	for _, p := range ports {
		list = append(list, p)
	}
	slices.SortFunc(list, func(a, b app.PortStatus) int {
		return cmp.Or(cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(port(a.Guest), port(b.Guest)), cmp.Compare(a.Guest, b.Guest))
	})
	return list
}

func port(addr string) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(p)
	return n
}
