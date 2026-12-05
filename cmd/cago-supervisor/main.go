// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command cago-supervisor is the per-Machine host-side process. cagod's Lima
// runtime starts it as `cago-supervisor [--debug] hostagent ... INSTANCE`.
package main

import (
	"fmt"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"

	"github.com/kakala666/cago/internal/supervisor"
	"github.com/kakala666/cago/internal/version"
)

func main() {
	root := &cobra.Command{
		Use:           "cago-supervisor",
		Short:         "Per-Machine host agent of Cago (started by cagod, not by users)",
		Version:       version.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	debug := root.PersistentFlags().Bool("debug", false, "debug logging")
	root.PersistentPreRun = func(*cobra.Command, []string) {
		if *debug {
			logrus.SetLevel(logrus.DebugLevel)
		}
	}
	root.AddCommand(supervisor.NewHostagentCommand())
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "cago-supervisor:", err)
		os.Exit(1)
	}
}
