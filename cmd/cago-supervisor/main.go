// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kakala666/cago/internal/version"
)

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Fprintf(os.Stdout, "cago-supervisor %s\n", version.Version)
		return
	}
	fmt.Fprintln(os.Stderr, "cago-supervisor: not implemented yet")
	os.Exit(1)
}
