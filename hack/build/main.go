// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command build compiles Cago into _output/bin without make:
//
//	go run ./hack/build
//
// It builds cago, cagod and cago-supervisor for the host, and Lima's guest
// agent for Linux guests (amd64 and arm64), gzipped as Lima expects:
// lima-guestagent.Linux-<arch>.gz next to cagod, and Mutagen's agent likewise
// (mutagen-agent.Linux-<arch>.gz). On Linux it fetches virtiofsd. CAGO_GUEST_ARCHES (e.g.
// "amd64") limits the guest architectures, to save time in CI.
package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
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
	if err := build(); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func build() error {
	out, err := filepath.Abs(filepath.Join("_output", "bin"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, cmd := range []string{"cago", "cagod", "cago-supervisor"} {
		if err := goBuild("", nil, filepath.Join(out, cmd+suffix), "./cmd/"+cmd); err != nil {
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
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		if err := fetchVirtiofsd(filepath.Join(out, "virtiofsd")); err != nil {
			return err
		}
	}
	fmt.Fprintln(os.Stdout, "built into", out)
	return nil
}

// virtiofsd shares Mounts into Machines on Linux hosts (QEMU's virtiofs). It
// is Rust: Cago ships upstream's static build, pinned. Upstream builds no
// arm64 binary.
const (
	virtiofsdURL    = "https://gitlab.com/-/project/21523468/uploads/6b2e3aa5a9eca867555753993fcaf407/virtiofsd-v1.15.0.zip"
	virtiofsdSHA256 = "e31a0a22e811d30a24d528b7082f1b46ca2564cec1c4980d7c85306c717744c7"
	virtiofsdInZip  = "target/x86_64-unknown-linux-musl/release/virtiofsd"
)

// fetchVirtiofsd puts virtiofsd at dest unless it is already there.
func fetchVirtiofsd(dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	fmt.Fprintln(os.Stdout, "fetching", virtiofsdURL)
	resp, err := http.Get(virtiofsdURL) //nolint:noctx // a build step, bounded by the client's defaults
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
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != virtiofsdSHA256 {
		return fmt.Errorf("virtiofsd download does not match its pinned SHA-256")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	f, err := zr.Open(virtiofsdInZip)
	if err != nil {
		return err
	}
	defer f.Close()
	binary, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, binary, 0o755) //nolint:gosec // an executable
}

// goBuild runs `go build` in dir (the main module if empty) with extra env.
func goBuild(dir string, env []string, output, pkg string) error {
	args := []string{"build", "-trimpath", "-o", output, pkg}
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
