// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command toolscripts writes the default Tools' scripts, at their default
// versions, as numbered files to run in order:
//
//	go run ./hack/toolscripts DIR
//
// The Golden Image is the Minimal Image with these run (ADR-0014): the same
// scripts a Machine on the Minimal Image runs at first boot.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kakala666/cago/internal/builtin"
	"github.com/kakala666/cago/internal/domain"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: toolscripts DIR")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "toolscripts:", err)
		os.Exit(1)
	}
}

func write(dir string) error {
	defs, err := builtin.Tools()
	if err != nil {
		return err
	}
	tools, err := domain.ResolveTools(nil, true, defs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i, t := range tools {
		if !t.Definition.AsRoot {
			// The image is built as root; a Tool for the Machine's user
			// cannot be in it.
			return fmt.Errorf("default tool %s runs as the user, not root", t.Definition.Name)
		}
		name := filepath.Join(dir, fmt.Sprintf("%02d-%s.sh", i+1, t.Definition.Name))
		if err := os.WriteFile(name, []byte("#!/bin/bash\n"+t.Script()), 0o755); err != nil { //nolint:gosec // scripts to run
			return err
		}
	}
	return nil
}
