// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"

	limaruntime "github.com/kakala666/cago/internal/runtime/lima"
	"github.com/kakala666/cago/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Fprintf(os.Stdout, "cagod %s (lima %s)\n", version.Version, limaruntime.EngineVersion())
		return
	}
	fmt.Fprintln(os.Stderr, "cagod: not implemented yet")
	os.Exit(1)
}
