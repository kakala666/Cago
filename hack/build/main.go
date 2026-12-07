// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command build compiles Cago into _output/bin without make:
//
//	go run ./hack/build
//
// It builds cago, cagod and cago-supervisor for the host, and Lima's guest
// agent for Linux guests (amd64 and arm64), gzipped as Lima expects:
// lima-guestagent.Linux-<arch>.gz next to cagod, and Mutagen's agent likewise
// (mutagen-agent.Linux-<arch>.gz). On Linux it fetches virtiofsd, on Windows
// Cago's QEMU (into qemu/). CAGO_GUEST_ARCHES (e.g. "amd64") limits the guest
// architectures, to save time in CI. CAGO_VERSION, when set, is the version
// the commands report.
//
// It also builds the desktop UI, cago-ui: the frontend with pnpm, then the
// program that embeds it. On Linux that needs cgo and the development
// packages of GTK 4 and WebKitGTK 6.0, and cago-ui is a launcher script that
// checks for those libraries before it runs the program, cago-ui-bin.
// -ui=skip leaves the UI out (for CI jobs that do not use it), -ui=only builds
// nothing else.
package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func main() {
	ui := flag.String("ui", "include", "the desktop UI: include, skip, or only")
	flag.Parse()
	if !slices.Contains([]string{"include", "skip", "only"}, *ui) {
		fmt.Fprintln(os.Stderr, "build: -ui must be include, skip or only")
		os.Exit(2)
	}
	if err := build(*ui); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func build(ui string) error {
	out, err := filepath.Abs(filepath.Join("_output", "bin"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if ui != "skip" {
		if err := buildUI(out); err != nil {
			return err
		}
	}
	if ui != "only" {
		if err := buildCLI(out); err != nil {
			return err
		}
	}
	fmt.Fprintln(os.Stdout, "built into", out)
	return nil
}

// buildCLI builds everything but the desktop UI into out.
func buildCLI(out string) error {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, cmd := range []string{"cago", "cagod", "cago-supervisor"} {
		f := commandFlags(runtime.GOOS, cmd, os.Getenv("CAGO_VERSION"))
		if err := goBuild("", f.Env, filepath.Join(out, cmd+suffix), "./cmd/"+cmd, f.Args...); err != nil {
			return err
		}
	}
	for goarch, limaArch := range map[string]string{"amd64": "x86_64", "arm64": "aarch64"} {
		if want := os.Getenv("CAGO_GUEST_ARCHES"); want != "" && !slices.Contains(strings.Split(want, ","), goarch) {
			continue
		}
		raw := filepath.Join(out, "lima-guestagent.Linux-"+limaArch)
		env := []string{"GOOS=linux", "GOARCH=" + goarch, "CGO_ENABLED=0"}
		if err := goBuild("third_party/lima", env, raw, "./cmd/lima-guestagent"); err != nil {
			return err
		}
		if err := gzipFile(raw); err != nil {
			return err
		}
		// Mutagen's agent, for syncing the Workspace on Windows (ADR-0013),
		// from Cago's copy of Mutagen: without the SSPL parts.
		agent := filepath.Join(out, "mutagen-agent.Linux-"+limaArch)
		if err := goBuild("third_party/mutagen", append(env, "GOFLAGS=-tags=mutagenagent"), agent, "./cmd/mutagen-agent"); err != nil {
			return err
		}
		if err := gzipFile(agent); err != nil {
			return err
		}
	}
	if src, ok := virtiofsdSources[runtime.GOARCH]; ok && runtime.GOOS == "linux" {
		if err := fetchVirtiofsd(src, filepath.Join(out, "virtiofsd")); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		if err := fetchQEMU(filepath.Join(out, "qemu")); err != nil {
			return err
		}
	}
	return nil
}

// buildUI builds the frontend (into ui/dist/app), then cago-ui, which embeds
// it. On Linux the program is cago-ui-bin, behind the launcher script
// cago-ui.
func buildUI(out string) error {
	for _, args := range [][]string{
		{"-C", "ui", "install", "--frozen-lockfile"},
		{"-C", "ui", "build"},
	} {
		cmd := exec.Command("pnpm", args...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		fmt.Fprintln(os.Stdout, "pnpm", args)
		if err := cmd.Run(); errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("the desktop UI needs pnpm (see ui/package.json), or leave it out with -ui=skip: %w", err)
		} else if err != nil {
			return err
		}
	}
	f := commandFlags(runtime.GOOS, "cago-ui", os.Getenv("CAGO_VERSION"))
	switch runtime.GOOS {
	case "windows":
		return goBuild("", f.Env, filepath.Join(out, "cago-ui.exe"), "./cmd/cago-ui", f.Args...)
	case "linux":
		if err := goBuild("", f.Env, filepath.Join(out, "cago-ui-bin"), "./cmd/cago-ui", f.Args...); err != nil {
			return err
		}
		launcher, err := os.ReadFile(filepath.Join("cmd", "cago-ui", "launcher", "cago-ui.sh"))
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, "cago-ui"), launcher, 0o755) //nolint:gosec // an executable
	default:
		return goBuild("", f.Env, filepath.Join(out, "cago-ui"), "./cmd/cago-ui", f.Args...)
	}
}

// goFlags are the extra arguments and environment of one `go build`.
type goFlags struct {
	Args, Env []string
}

// commandFlags returns how to build one of Cago's commands for goos: with
// the version, when one is given, and for the desktop UI the flags of a
// release build of Wails.
func commandFlags(goos, cmd, version string) goFlags {
	var f goFlags
	var ldflags []string
	if version != "" {
		ldflags = append(ldflags, "-X github.com/kakala666/cago/internal/version.Version="+version)
	}
	if cmd == "cago-ui" {
		// Without developer tools and the development server's proxy.
		f.Args = append(f.Args, "-tags=production")
		if goos == "windows" {
			// Wails needs no cgo on Windows; no console window either.
			f.Env = []string{"CGO_ENABLED=0"}
			ldflags = append(ldflags, "-H windowsgui")
		} else {
			f.Env = []string{"CGO_ENABLED=1"}
		}
	}
	// One -ldflags: a second would replace the first.
	if len(ldflags) > 0 {
		f.Args = append(f.Args, "-ldflags="+strings.Join(ldflags, " "))
	}
	return f
}

// virtiofsdSource is where a static virtiofsd v1.15.0 build comes from, pinned
// by its SHA-256: a zip, or the binary itself (InZip empty).
type virtiofsdSource struct {
	URL, SHA256, InZip string
}

// virtiofsd shares Mounts into Machines on Linux hosts (QEMU's virtiofs). It
// is Rust: Cago ships upstream's static x86_64 build, and for arm64, which
// upstream does not build, its own build of the same tag
// (.github/workflows/virtiofsd.yml).
var virtiofsdSources = map[string]virtiofsdSource{
	"amd64": {
		URL:    "https://gitlab.com/-/project/21523468/uploads/6b2e3aa5a9eca867555753993fcaf407/virtiofsd-v1.15.0.zip",
		SHA256: "e31a0a22e811d30a24d528b7082f1b46ca2564cec1c4980d7c85306c717744c7",
		InZip:  "target/x86_64-unknown-linux-musl/release/virtiofsd",
	},
	"arm64": {
		URL:    "https://github.com/kakala666/Cago/releases/download/virtiofsd-v1.15.0-cago1/virtiofsd-v1.15.0-aarch64",
		SHA256: "c1da03f37a1bcbf8fe67cf6a5dfcd1eb5699949bb27d5684f97fb10b187fea05",
	},
}

// fetchVirtiofsd puts virtiofsd at dest unless it is already there.
func fetchVirtiofsd(src virtiofsdSource, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	fmt.Fprintln(os.Stdout, "fetching", src.URL)
	resp, err := http.Get(src.URL) //nolint:noctx // a build step, bounded by the client's defaults
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching virtiofsd: %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != src.SHA256 {
		return fmt.Errorf("virtiofsd download does not match its pinned SHA-256")
	}
	binary := data
	if src.InZip != "" {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		f, err := zr.Open(src.InZip)
		if err != nil {
			return err
		}
		defer f.Close()
		if binary, err = io.ReadAll(f); err != nil {
			return err
		}
	}
	return os.WriteFile(dest, binary, 0o755) //nolint:gosec // an executable
}

// Cago's QEMU for Windows: QEMU with fixes for WHPX under nested
// virtualization, and every DLL it needs (release qemu-11.1.93-cago1).
const (
	qemuURL    = "https://github.com/kakala666/Cago/releases/download/qemu-11.1.93-cago1/qemu-w64-11.1.93-cago1.zip"
	qemuSHA512 = "75f17eee7267be1fa282735bb0c882a111331fa0fdc792be928607a972564ecf575a49db9f967e25f8c25b529c0d44e4c2f19fe56b35ef5ca9af7992123f2ef7"
	// qemuStamp, inside the directory, names the zip it came from.
	qemuStamp = ".cago-qemu"
)

// fetchQEMU unpacks Cago's QEMU into dir unless that build is already there.
func fetchQEMU(dir string) error {
	if stamp, err := os.ReadFile(filepath.Join(dir, qemuStamp)); err == nil && string(stamp) == qemuSHA512 {
		return nil
	}
	fmt.Fprintln(os.Stdout, "fetching", qemuURL)
	resp, err := http.Get(qemuURL) //nolint:noctx // a build step, bounded by the client's defaults
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching QEMU: %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if sum := sha512.Sum512(data); hex.EncodeToString(sum[:]) != qemuSHA512 {
		return fmt.Errorf("QEMU download does not match its pinned SHA-512")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for _, f := range zr.File {
		if err := unzipFile(f, dir); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, qemuStamp), []byte(qemuSHA512), 0o644) //nolint:gosec // not secret
}

// unzipFile writes one entry of a zip under dir, refusing paths that leave it.
func unzipFile(f *zip.File, dir string) error {
	dest := filepath.Join(dir, filepath.FromSlash(f.Name))
	if !strings.HasPrefix(dest, filepath.Clean(dir)+string(filepath.Separator)) {
		return fmt.Errorf("zip entry %q leaves %s", f.Name, dir)
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(dest, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest) //nolint:gosec // dest is checked to lie inside dir
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil { //nolint:gosec // our own pinned archive
		out.Close()
		return err
	}
	return out.Close()
}

// goBuild runs `go build` in dir (the main module if empty) with extra env
// and flags.
func goBuild(dir string, env []string, output, pkg string, flags ...string) error {
	args := append(append([]string{"build", "-trimpath"}, flags...), "-o", output, pkg)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fmt.Fprintln(os.Stdout, "go", args, env)
	return cmd.Run()
}

// gzipFile replaces path with path.gz.
func gzipFile(path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	out, err := os.Create(path + ".gz")
	if err != nil {
		in.Close()
		return err
	}
	zw := gzip.NewWriter(out)
	_, err = io.Copy(zw, in)
	in.Close()
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Remove(path)
}
