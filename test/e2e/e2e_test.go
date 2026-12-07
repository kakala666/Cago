// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

// Package e2e runs the built binaries against a real VM: cagod, the CLI and
// cago-supervisor with Lima and QEMU. It runs in CI only. Build first with
// `go run ./hack/build`. Set CAGO_E2E_HOME to a short, fixed directory: Lima's
// sockets must fit in 108 characters, and the downloaded image is cached in
// its images/ subdirectory, so a fixed directory downloads it only once.
package e2e

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/platform"
	"github.com/kakala666/cago/internal/secrets"
)

// smallTemplate keeps the test machine small: it may run beside real Machines.
const smallTemplate = `apiVersion: cago/v1
kind: Template
name: e2e-small
description: E2E test machine
resources:
  cpus: 2
  memory: 2GiB
  disk: 20GiB
`

type harness struct {
	t       *testing.T
	bin     string
	env     []string
	dataDir string
	vms     *vmProcesses
	// endpoint is the test's cagod's, for what the CLI does not show.
	endpoint platform.Endpoint
}

// watchEvents subscribes to the events of machine, as the desktop UI will,
// and returns them as they come until ctx is done.
func (h harness) watchEvents(ctx context.Context, machine string) <-chan *cagov1.WatchEventsResponse {
	h.t.Helper()
	conn, err := grpc.NewClient("passthrough:///cagod",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return platform.Dial(ctx, h.endpoint) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	assert.NilError(h.t, err)
	stream, err := cagov1.NewCagoServiceClient(conn).WatchEvents(ctx, &cagov1.WatchEventsRequest{Machine: machine})
	assert.NilError(h.t, err)
	_, err = stream.Header() // subscribed
	assert.NilError(h.t, err)
	events := make(chan *cagov1.WatchEventsResponse, 1024)
	go func() {
		defer conn.Close()
		defer close(events)
		for {
			ev, err := stream.Recv()
			if err != nil {
				return
			}
			select {
			case events <- ev:
			default: // the test reads only what it looks for
			}
		}
	}()
	return events
}

// vmProcesses remembers every VM and host agent process the test's Machines
// ran, so the cleanup can kill those still running even after their PID
// files are gone: Lima's forced stop deletes the PID files whether or not it
// managed to end the processes. Each is held open (a handle on Windows, a
// pidfd on Linux), so a reused PID cannot make the cleanup kill another
// process.
type vmProcesses struct {
	mu    sync.Mutex
	procs map[int]*os.Process
	order []int // the VMs before their host agents: they hold the disks
}

// record remembers the processes the PID files under limaHome name now.
func (v *vmProcesses) record(limaHome string) {
	instances, _ := os.ReadDir(limaHome)
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, inst := range instances {
		if !inst.IsDir() || strings.HasPrefix(inst.Name(), "_") {
			continue
		}
		for _, pidFile := range []string{"qemu.pid", "ha.pid"} {
			pid, ok := readPIDFile(filepath.Join(limaHome, inst.Name(), pidFile))
			if !ok || v.procs[pid] != nil {
				continue
			}
			if p, err := os.FindProcess(pid); err == nil {
				if v.procs == nil {
					v.procs = map[int]*os.Process{}
				}
				v.procs[pid] = p
				v.order = append(v.order, pid)
			}
		}
	}
}

// killAll kills the remembered processes that are still running.
func (v *vmProcesses) killAll(t *testing.T) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, pid := range v.order {
		p := v.procs[pid]
		if p.Kill() == nil {
			t.Logf("killed VM process %d left behind", pid)
			_, _ = p.Wait()
		}
		_ = p.Release()
	}
	v.procs, v.order = nil, nil
}

func (h harness) exe(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(h.bin, name)
}

// cago runs the CLI and returns stdout, stderr and the exit code.
func (h harness) cago(ctx context.Context, stdin string, args ...string) (stdout, stderr string, code int) {
	h.t.Helper()
	if len(args) == 2 && args[0] == "rm" {
		// The Machine's logs go with it.
		logBootSteps(h.t, filepath.Join(h.dataDir, "lima", args[1]))
	}
	cmd := exec.CommandContext(ctx, h.exe("cago"), args...)
	cmd.Env = h.env
	cmd.Stdin = strings.NewReader(stdin)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	err := cmd.Run()
	h.vms.record(filepath.Join(h.dataDir, "lima"))
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else {
		assert.NilError(h.t, err)
	}
	stdout, stderr = outBuf.String(), errBuf.String()
	h.t.Logf("cago %s -> %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), code, stdout, stderr)
	return stdout, stderr, code
}

// cleanupRm removes a Machine after a test, failed or not. It is bounded, so a
// hang cannot hold up the cleanup that kills what the test left behind.
func (h harness) cleanupRm(name string) {
	if h.t.Failed() {
		// The Machine's own logs go with it.
		dumpLogs(h.t, filepath.Join(h.dataDir, "lima", name))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute) // not t.Context(): cancelled by then
	defer cancel()
	h.cago(ctx, "", "rm", name)
}

func (h harness) mustCago(ctx context.Context, stdin string, args ...string) string {
	h.t.Helper()
	out, _, code := h.cago(ctx, stdin, args...)
	assert.Equal(h.t, code, 0, "cago %s", strings.Join(args, " "))
	return out
}

func start(t *testing.T) harness {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	assert.NilError(t, err)
	dataDir := os.Getenv("CAGO_E2E_HOME")
	if dataDir == "" {
		dataDir = t.TempDir()
	}
	h := harness{
		t:       t,
		bin:     filepath.Join(root, "_output", "bin"),
		env:     append(os.Environ(), "CAGO_HOME="+dataDir, "CAGO_LANG=en"),
		dataDir: dataDir,
		vms:     &vmProcesses{},
	}
	// Never touch a real Installation: the test must have a namespace (pipe
	// or socket, credential store) of its own.
	hostEnv, err := platform.CurrentEnv()
	assert.NilError(t, err)
	hostEnv.Getenv = func(k string) string {
		if k == "CAGO_HOME" {
			return dataDir
		}
		return os.Getenv(k)
	}
	namespace, err := platform.Namespace(hostEnv)
	assert.NilError(t, err)
	assert.Assert(t, namespace != "cago", "CAGO_E2E_HOME %s is the default data directory of real use", dataDir)
	configDir, err := platform.ConfigDir(hostEnv)
	assert.NilError(t, err)
	h.endpoint, err = platform.EndpointFor(hostEnv, configDir)
	assert.NilError(t, err)

	assert.NilError(t, os.MkdirAll(dataDir, 0o700))
	cleanUp(t, dataDir, namespace, nil) // what a previous, failed run left behind
	assert.NilError(t, os.MkdirAll(filepath.Join(dataDir, "templates"), 0o700))
	assert.NilError(t, os.WriteFile(filepath.Join(dataDir, "templates", "e2e-small.yaml"), []byte(smallTemplate), 0o600))

	t.Cleanup(func() {
		if t.Failed() {
			dumpLogs(t, dataDir)
		}
		cleanUp(t, dataDir, namespace, h.vms)
	})

	// cagod is not running: the first command starts it in the background.
	_, stderr, code := h.cago(t.Context(), "", "version")
	assert.Equal(t, code, 0, "the CLI starts cagod: %s", stderr)
	assert.Assert(t, strings.Contains(stderr, "starting it in the background"), stderr)
	_, stderr, code = h.cago(t.Context(), "", "version")
	assert.Equal(t, code, 0, stderr)
	assert.Equal(t, stderr, "", "cagod is running now and is not started again")
	return h
}

// cleanUp leaves only the image cache and Lima's SSH key in dataDir: it
// kills cagod, every VM and host agent process the test ran (vms, if any)
// and every one the PID files name, removes all other data, and forgets the
// test's Secrets.
func cleanUp(t *testing.T, dataDir, namespace string, vms *vmProcesses) {
	t.Helper()
	// cagod first: it would start Machines and hold its log open.
	killPIDFile(t, platform.CagodPIDFile(dataDir))
	if vms != nil {
		vms.killAll(t)
	}
	limaHome := filepath.Join(dataDir, "lima")
	instances, _ := os.ReadDir(limaHome)
	for _, inst := range instances {
		if !inst.IsDir() || strings.HasPrefix(inst.Name(), "_") {
			continue
		}
		dir := filepath.Join(limaHome, inst.Name())
		for _, pidFile := range []string{"qemu.pid", "ha.pid"} { // the VM first: it holds the disks
			killPIDFile(t, filepath.Join(dir, pidFile))
		}
		removeAll(t, dir)
	}
	entries, _ := os.ReadDir(dataDir)
	for _, e := range entries {
		switch e.Name() {
		case "images", "lima":
		default:
			removeAll(t, filepath.Join(dataDir, e.Name()))
		}
	}
	keyring := secrets.NewKeyring(namespace)
	_ = keyring.DeleteSecret(context.Background(), //nolint:usetesting // runs in Cleanup, after t.Context() is cancelled
		domain.FromMachine, "e2e", "E2E_TOKEN")
	_ = keyring.DeleteSecret(context.Background(), //nolint:usetesting // as above
		domain.FromProxy, "proxied", domain.ProxyPasswordName)
}

func readPIDFile(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid, err == nil && pid > 0
}

func killPIDFile(t *testing.T, path string) {
	pid, ok := readPIDFile(path)
	if !ok {
		return
	}
	if p, err := os.FindProcess(pid); err == nil && p.Kill() == nil {
		t.Logf("killed process %d left behind (%s)", pid, path)
		_, _ = p.Wait()
	}
}

// removeAll retries for a while: on Windows a killed process's files stay
// locked until it has fully exited.
func removeAll(t *testing.T, path string) {
	var err error
	for range 20 {
		if err = os.RemoveAll(path); err == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Errorf("cleaning up: %v", err)
}

// logBootSteps prints when the Machine reached each step of its boot, even
// when the test passes: it tells where a slow boot spends its time.
func logBootSteps(t *testing.T, instDir string) {
	var steps strings.Builder
	// The host agent logs when QEMU starts; cagod, which waits for the
	// boot, logs each step reached.
	for _, path := range []string{
		filepath.Join(instDir, "ha.stderr.log"),
		filepath.Join(filepath.Dir(filepath.Dir(instDir)), "cagod.log"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(data)) {
			if strings.Contains(line, "/5)") || strings.Contains(line, "READY") || strings.Contains(line, "Starting QEMU") {
				steps.WriteString(line)
			}
		}
	}
	t.Logf("boot steps of %s:\n%s", filepath.Base(instDir), steps.String())
}

// dumpLogs prints cagod's log and every Lima instance log after a failure.
func dumpLogs(t *testing.T, dataDir string) {
	_ = filepath.WalkDir(dataDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".log") {
			return nil
		}
		limit := 6 * 1024
		if strings.HasPrefix(filepath.Base(path), "serial") {
			limit = 2 * 1024 // the console logs are long and rarely the cause
		}
		data, _ := os.ReadFile(path)
		if len(data) > limit {
			data = data[len(data)-limit:]
		}
		t.Logf("==> %s <==\n%s", path, data)
		return nil
	})
}

// TestDoctor: the hosts the E2E tests run on can run Machines, so every Host
// Check passes or at most warns.
func TestDoctor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	h := start(t)

	out := h.mustCago(ctx, "", "doctor")
	assert.Assert(t, !strings.Contains(out, "[FAIL]"), out)
	if runtime.GOOS == "linux" {
		assert.Assert(t, strings.Contains(out, "[ok] QEMU: qemu-system-"), out)
		assert.Assert(t, strings.Contains(out, "[ok] KVM: "), out)
		assert.Assert(t, strings.Contains(out, "[ok] Secret Service: "), out)
		if os.Getenv("CAGO_E2E_VIRTIOFS") == "1" { // sudo cago setup ran
			assert.Assert(t, strings.Contains(out, "[ok] virtiofsd: "), out)
		}
	}
}

func TestMachineLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Minute)
	defer cancel()
	h := start(t)

	h.mustCago(ctx, "", "create", "e2e", "--template", "e2e-small")
	t.Cleanup(func() { h.cleanupRm("e2e") })

	// The start shows its progress; not on a terminal, one line per step,
	// without control characters. The image may already be downloaded.
	out := h.mustCago(ctx, "", "start", "e2e")
	var steps []string
	for line := range strings.Lines(out) {
		assert.Assert(t, !strings.ContainsAny(line, "\r\x1b"), "control characters: %q", line)
		if step := strings.TrimSpace(line); step != "e2e: downloading the image" {
			steps = append(steps, step)
		}
	}
	assert.DeepEqual(t, steps, []string{
		"e2e: starting", "e2e: booting", "e2e: running the init scripts", "e2e: running", "Started machine e2e.",
	})

	out = h.mustCago(ctx, "", "e2e", "uname", "-s")
	assert.Equal(t, strings.TrimSpace(out), "Linux")

	_, _, code := h.cago(ctx, "", "e2e", "sh", "-c", "exit 3")
	assert.Equal(t, code, 3, "the command's exit code is passed through")

	out = h.mustCago(ctx, "", "e2e", "whoami")
	assert.Equal(t, strings.TrimSpace(out), "cago", "ADR-0009")

	out = h.mustCago(ctx, "", "e2e", "node", "--version")
	assert.Assert(t, strings.HasPrefix(out, "v24."), "the Golden Image holds the default Tools: %s", out)

	if runtime.GOARCH == "amd64" {
		// Not qemu64 (kakala666/Cago#2): tools such as Bun need SSE4.2 and AVX.
		h.mustCago(ctx, "", "e2e", "sh", "-c", "grep -qw sse4_2 /proc/cpuinfo && grep -qw avx /proc/cpuinfo")
	}

	// A port the Machine listens on is forwarded to the host; the host's
	// port of the same number is taken here, so it lands on another one,
	// which `cago ports` tells.
	var lc net.ListenConfig
	taken, err := lc.Listen(ctx, "tcp", "127.0.0.1:8765")
	assert.NilError(t, err)
	defer taken.Close()
	watchCtx, stopWatching := context.WithCancel(ctx)
	defer stopWatching()
	events := h.watchEvents(watchCtx, "e2e")
	h.mustCago(ctx, "", "e2e", "sh", "-c", "mkdir -p /tmp/www && echo served-from-the-machine > /tmp/www/index.html && "+
		"nohup python3 -m http.server 8765 --directory /tmp/www >/dev/null 2>&1 &")
	var hostAddr string
	deadline := time.Now().Add(2 * time.Minute)
	for hostAddr == "" {
		assert.Assert(t, time.Now().Before(deadline), "port 8765 was not forwarded")
		out := h.mustCago(ctx, "", "ports", "e2e")
		for line := range strings.Lines(out) {
			if f := strings.Fields(line); len(f) == 3 && strings.HasSuffix(f[1], ":8765") {
				hostAddr = f[2]
			}
		}
		time.Sleep(2 * time.Second)
	}
	assert.Assert(t, hostAddr != "127.0.0.1:8765", "the taken port must not be reused: %s", hostAddr)
	// A subscriber is told of the new Port Forward, where it really listens.
	timeout := time.After(time.Minute)
	for told := false; !told; {
		select {
		case ev, ok := <-events:
			assert.Assert(t, ok, "the event stream ended")
			p := ev.GetPortChanged()
			told = p != nil && !p.GetRemoved() && strings.HasSuffix(p.GetPort().GetGuestAddress(), ":8765") &&
				p.GetPort().GetHostAddress() == hostAddr
		case <-timeout:
			assert.Assert(t, false, "no event of port 8765 forwarded to %s", hostAddr)
		}
	}
	stopWatching()
	resp, err := http.Get("http://" + hostAddr + "/") //nolint:noctx // bounded by the client's default transport and the test
	assert.NilError(t, err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	assert.Assert(t, strings.Contains(string(body), "served-from-the-machine"), string(body))

	h.mustCago(ctx, "it's a $ecret\n", "secret", "set", "e2e", "E2E_TOKEN")
	h.mustCago(ctx, "", "stop", "e2e")
	assert.Equal(t, machineStatus(t, h.mustCago(ctx, "", "ls"), "e2e"), "stopped")
	// A command starts the stopped Machine first, and runs. The start's
	// progress goes to stderr, one line per step (not a terminal); stdout is
	// the command's alone.
	out, stderr, code := h.cago(ctx, "", "run", "e2e", "--", "printenv", "E2E_TOKEN")
	assert.Equal(t, code, 0, stderr)
	assert.Equal(t, out, "it's a $ecret\n", "secrets are injected on start")
	assert.Assert(t, !strings.ContainsAny(stderr, "\r\x1b"), "control characters: %q", stderr)
	for _, step := range []string{"e2e: starting\n", "e2e: booting\n", "e2e: running\n"} {
		assert.Assert(t, strings.Contains(stderr, step), "%q in %q", step, stderr)
	}
	assert.Equal(t, machineStatus(t, h.mustCago(ctx, "", "ls"), "e2e"), "running")

	h.mustCago(ctx, "", "stop", "e2e")
	h.mustCago(ctx, "", "rm", "e2e")
	out = h.mustCago(ctx, "", "ls")
	assert.Assert(t, !strings.Contains(out, "e2e"), out)
}

// TestEgressProxy checks ADR-0003 on a real Machine: with a proxy, the
// Machine's connections reach the proxy by name, and without the proxy the
// Machine has no network rather than a direct one.
func TestEgressProxy(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Minute)
	defer cancel()
	h := start(t)

	// The proxy answers CONNECTs to example.test with a tiny web server of
	// its own, so the test needs no Internet, and refuses all others.
	var mu sync.Mutex
	var asked []string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "hello-through-the-proxy")
	}))
	defer web.Close()
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3cret"))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != wantAuth {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		mu.Lock()
		asked = append(asked, r.Host)
		mu.Unlock()
		if r.Host != "example.test:80" {
			// Refuse at once what the Machine reaches by itself (apt at
			// first boot): handed the web server, it waited for timeouts,
			// minutes in CI.
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var d net.Dialer
		out, err := d.DialContext(r.Context(), "tcp", web.Listener.Addr().String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		in, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			out.Close()
			return
		}
		go func() { _, _ = io.Copy(out, buf); out.Close() }()
		_, _ = io.Copy(in, out)
		in.Close()
	}))
	template := "apiVersion: cago/v1\nkind: Template\nname: e2e-proxy\nresources:\n  cpus: 2\n  memory: 2GiB\n  disk: 20GiB\n" +
		"egress:\n  mode: proxy\n  proxy: http://alice@" + proxy.Listener.Addr().String() + "\n"
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "templates", "e2e-proxy.yaml"), []byte(template), 0o600))

	// An Identity whose SSH key the Machine uses through its ssh-agent: the
	// key stays on the host.
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	assert.NilError(t, err)
	block, err := ssh.MarshalPrivateKey(priv, "e2e")
	assert.NilError(t, err)
	keyPath := filepath.Join(h.dataDir, "e2e-key")
	assert.NilError(t, os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600))
	pub, err := ssh.NewPublicKey(priv.Public())
	assert.NilError(t, err)
	assert.NilError(t, os.MkdirAll(filepath.Join(h.dataDir, "identities", "git"), 0o700))
	identity := "apiVersion: cago/v1\nkind: Identity\nname: git\nssh:\n  keys:\n    - " + filepath.ToSlash(keyPath) + "\n"
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "identities", "git", "identity.yaml"), []byte(identity), 0o600))

	h.mustCago(ctx, "", "create", "proxied", "--template", "e2e-proxy", "--identity", "git")
	t.Cleanup(func() { h.cleanupRm("proxied") })
	// cago-supervisor reads it from the credential store; the Machine never sees it.
	h.mustCago(ctx, "s3cret\n", "secret", "set", "--proxy", "proxied")

	// bash's /dev/tcp resolves with the system resolver, i.e. the Machine's DNS.
	const get = `exec 3<>/dev/tcp/example.test/80 && printf 'GET / HTTP/1.0\r\nHost: example.test\r\n\r\n' >&3 && cat <&3`
	out := h.mustCago(ctx, "", "proxied", "bash", "-c", get)
	assert.Assert(t, strings.Contains(out, "hello-through-the-proxy"), out)
	// Everything the Machine reaches goes through the proxy (apt's package
	// downloads at first boot too), and always by name: the host resolves
	// none of the Machine's names.
	mu.Lock()
	assert.Assert(t, slices.Contains(asked, "example.test:80"), "%v", asked)
	for _, dest := range asked {
		host, _, err := net.SplitHostPort(dest)
		assert.NilError(t, err)
		assert.Assert(t, net.ParseIP(host) == nil, "the proxy was given an address, not a name: %v", asked)
	}
	mu.Unlock()

	out = h.mustCago(ctx, "", "proxied", "ssh-add", "-l")
	assert.Assert(t, strings.Contains(out, ssh.FingerprintSHA256(pub)), "the Identity's key is in the Machine's agent: %s", out)
	// grep exits 2 on unreadable files even when it finds something, so judge by what it prints.
	out = h.mustCago(ctx, "", "proxied", "sh", "-c", "grep -rl 'OPENSSH PRIVATE KEY' ~ /tmp /run 2>/dev/null; true")
	assert.Equal(t, strings.TrimSpace(out), "", "the private key must not be in the Machine as a file")
	assert.Assert(t, !strings.Contains(h.mustCago(ctx, "", "proxied", "ssh-add", "-l"), h.dataDir),
		"the agent must not tell the Machine where the key lives on the host")

	proxy.Close()
	_, _, code := h.cago(ctx, "", "proxied", "bash", "-c", get)
	assert.Assert(t, code != 0, "without its proxy the Machine has no network")

	h.mustCago(ctx, "", "stop", "proxied")
	h.mustCago(ctx, "", "rm", "proxied")
}

// TestMounts checks Mounts on a real Machine: a shared one, which the host
// shares natively (virtiofs) or over SSHFS, and a synced one, kept as a
// synchronized copy (ADR-0013). Either way, changes show on the other side.
func TestMounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Minute)
	defer cancel()
	h := start(t)

	host := filepath.Join(h.dataDir, "app")
	shared := filepath.Join(h.dataDir, "shared")
	assert.NilError(t, os.MkdirAll(filepath.Join(host, "src"), 0o755))
	assert.NilError(t, os.MkdirAll(shared, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(host, "src", "main.go"), []byte("package main"), 0o644))
	assert.NilError(t, os.MkdirAll(filepath.Join(host, "node_modules", "left-pad"), 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(host, "node_modules", "left-pad", "index.js"), []byte("host build"), 0o644))
	template := "apiVersion: cago/v1\nkind: Template\nname: e2e-mounts\nresources:\n  cpus: 2\n  memory: 2GiB\n  disk: 20GiB\n" +
		"mounts:\n- host: '" + host + "'\n  target: /work/app\n  writable: true\n  sync: true\n" +
		"- host: '" + shared + "'\n  target: /work/shared\n  writable: true\nworkdir: /work/app\n"
	assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "templates", "e2e-mounts.yaml"), []byte(template), 0o600))

	h.mustCago(ctx, "", "create", "mounts", "--template", "e2e-mounts")
	t.Cleanup(func() { h.cleanupRm("mounts") })

	// Commands start in the workdir, whose synced copy already holds the
	// host's files; it is a directory of the Machine, not a mount.
	out := h.mustCago(ctx, "", "mounts", "sh", "-c", "pwd && cat src/main.go")
	assert.Equal(t, out, "/work/app\npackage main")
	_, _, code := h.cago(ctx, "", "mounts", "mountpoint", "-q", "/work/app")
	assert.Assert(t, code != 0, "the synced Mount is mounted")
	// Where the host allows Cago's virtiofsd its sandbox (CI installs the
	// AppArmor profile), shared Mounts must not have fallen back to SSHFS.
	virtiofs := os.Getenv("CAGO_E2E_VIRTIOFS") == "1"
	if virtiofs {
		out := h.mustCago(ctx, "", "mounts", "findmnt", "-n", "-o", "FSTYPE", "/work/shared")
		assert.Equal(t, strings.TrimSpace(out), "virtiofs")
	}

	for _, dir := range []struct{ host, guest string }{{host, "/work/app"}, {shared, "/work/shared"}} {
		h.mustCago(ctx, "", "mounts", "sh", "-c", "echo from-the-machine > "+dir.guest+"/made-in-machine.txt")
		eventually(t, func() bool {
			data, err := os.ReadFile(filepath.Join(dir.host, "made-in-machine.txt"))
			return err == nil && string(data) == "from-the-machine\n"
		}, "a file made in the Machine reaches the host: "+dir.guest)
		assert.NilError(t, os.WriteFile(filepath.Join(dir.host, "made-on-host.txt"), []byte("from-the-host"), 0o644))
		eventually(t, func() bool {
			out, _, code := h.cago(ctx, "", "mounts", "cat", dir.guest+"/made-on-host.txt")
			return code == 0 && out == "from-the-host"
		}, "a file made on the host reaches the Machine: "+dir.guest)
	}

	// A synced Mount's dependencies are each side's own: host builds do not
	// run in the Machine.
	_, _, code = h.cago(ctx, "", "mounts", "test", "-e", "node_modules")
	assert.Assert(t, code != 0, "the host's node_modules reached the Machine")
	h.mustCago(ctx, "", "mounts", "sh", "-c", "mkdir -p node_modules/esbuild && echo linux > node_modules/esbuild/bin")

	// A change made just before the Machine stops is not lost. Many, so that
	// the sync has not caught up by itself.
	h.mustCago(ctx, "", "mounts", "sh", "-c", "mkdir last && for i in $(seq 200); do echo last > last/$i.txt; done")
	h.mustCago(ctx, "", "stop", "mounts")
	for _, name := range []string{"1.txt", "200.txt"} {
		data, err := os.ReadFile(filepath.Join(host, "last", name))
		assert.NilError(t, err, "a change made just before the stop was lost")
		assert.Equal(t, string(data), "last\n")
	}
	_, err := os.Stat(filepath.Join(host, "node_modules", "esbuild"))
	assert.Assert(t, os.IsNotExist(err), "the Machine's node_modules reached the host")

	h.mustCago(ctx, "", "rm", "mounts")

	if virtiofs {
		// virtiofsd cannot share read-only: such a Mount is refused rather
		// than silently writable.
		readOnly := "apiVersion: cago/v1\nkind: Template\nname: e2e-ro\nresources:\n  cpus: 2\n  memory: 2GiB\n  disk: 20GiB\n" +
			"mounts:\n- host: '" + host + "'\n  target: /work/docs\n"
		assert.NilError(t, os.WriteFile(filepath.Join(h.dataDir, "templates", "e2e-ro.yaml"), []byte(readOnly), 0o600))
		h.mustCago(ctx, "", "create", "ro", "--template", "e2e-ro")
		t.Cleanup(func() { h.cleanupRm("ro") })
		_, stderr, code := h.cago(ctx, "", "ro", "true")
		assert.Assert(t, code != 0 && strings.Contains(stderr, "read-only"), "%d %s", code, stderr)
		h.mustCago(ctx, "", "rm", "ro")
	}
}

// TestSnapshots takes, restores and deletes Snapshots of a real disk: Lima
// restores and deletes by QEMU's snapshot ID, which Cago finds by name
// (kakala666/Cago#57). A note goes with its Snapshot: it stays when the
// Machine is restored to the Snapshot, and is removed with it.
func TestSnapshots(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Minute)
	defer cancel()
	h := start(t)
	const machine = "e2e-snap"
	notesFile := filepath.Join(h.dataDir, "machines", machine, "snapshot-notes.json")

	h.mustCago(ctx, "", "create", machine, "--template", "e2e-small")
	t.Cleanup(func() { h.cleanupRm(machine) })
	h.mustCago(ctx, "", "start", machine)
	h.mustCago(ctx, "", "stop", machine)
	h.mustCago(ctx, "", "snapshot", "create", machine, "base", "--note", "before the file")

	// The command starts the Machine again.
	h.mustCago(ctx, "", machine, "sh", "-c", "echo written > ~/after-base.txt && sync")
	h.mustCago(ctx, "", "stop", machine)
	h.mustCago(ctx, "", "snapshot", "create", machine, "later", "--note", "with the file")

	// base is QEMU's snapshot 1, later its 2: restoring base by its name
	// must not restore later.
	out := h.mustCago(ctx, "", "snapshot", "restore", machine, "base")
	assert.Equal(t, out, "Restored snapshot base.\n")
	_, _, code := h.cago(ctx, "", machine, "sh", "-c", "test -e ~/after-base.txt")
	assert.Assert(t, code != 0, "the file written after the snapshot is still there")
	h.mustCago(ctx, "", "stop", machine)
	ls := h.mustCago(ctx, "", "snapshot", "ls", machine)
	assert.Assert(t, snapshotListed(ls, "base", "before the file"), "the note stays after a restore:\n%s", ls)
	assert.Assert(t, snapshotListed(ls, "later", "with the file"), ls)

	out = h.mustCago(ctx, "", "snapshot", "rm", machine, "base")
	assert.Equal(t, out, "Deleted snapshot base.\n")
	ls = h.mustCago(ctx, "", "snapshot", "ls", machine)
	assert.Assert(t, !strings.Contains(ls, "base") && !strings.Contains(ls, "before the file"), "base is gone with its note:\n%s", ls)
	assert.Assert(t, snapshotListed(ls, "later", "with the file"), "only base is deleted:\n%s", ls)
	notes, err := os.ReadFile(notesFile)
	assert.NilError(t, err)
	assert.Assert(t, !strings.Contains(string(notes), "base") && strings.Contains(string(notes), "later"), string(notes))

	// later, now the only snapshot, is still restored by its name.
	h.mustCago(ctx, "", "snapshot", "restore", machine, "later")
	out = h.mustCago(ctx, "", machine, "sh", "-c", "cat ~/after-base.txt")
	assert.Equal(t, out, "written\n")
	h.mustCago(ctx, "", "stop", machine)

	_, stderr, code := h.cago(ctx, "", "snapshot", "rm", machine, "base")
	assert.Assert(t, code != 0, "a deleted snapshot is not found: %s", stderr)
	h.mustCago(ctx, "", "snapshot", "rm", machine, "later")
	ls = h.mustCago(ctx, "", "snapshot", "ls", machine)
	assert.Equal(t, len(strings.Split(strings.TrimRight(ls, "\n"), "\n")), 1, "only the header is left:\n%s", ls)
	_, err = os.Stat(notesFile)
	assert.Assert(t, os.IsNotExist(err), "no notes are left: %v", err)

	h.mustCago(ctx, "", "rm", machine)
}

// snapshotListed tells whether `cago snapshot ls` (its output ls) lists
// snap with note.
func snapshotListed(ls, snap, note string) bool {
	for line := range strings.Lines(ls) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == snap {
			return strings.HasSuffix(strings.TrimSpace(line), note)
		}
	}
	return false
}

// eventually waits up to a minute for cond.
func eventually(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(time.Minute)
	for !cond() {
		assert.Assert(t, time.Now().Before(deadline), what)
		time.Sleep(500 * time.Millisecond)
	}
}

// machineStatus is the status `cago ls` (its output ls) shows for machine.
func machineStatus(t *testing.T, ls, machine string) string {
	t.Helper()
	status := ""
	for line := range strings.Lines(ls) {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == machine {
			status = f[1]
			break
		}
	}
	assert.Assert(t, status != "", "cago ls does not list %s:\n%s", machine, ls)
	return status
}
