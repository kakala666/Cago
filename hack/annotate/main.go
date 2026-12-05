// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command annotate prints the tail of a log file as GitHub Actions error
// annotations, which can be read without access to the job logs:
//
//	go run ./hack/annotate e2e.log
package main

import (
	"fmt"
	"os"
	"strings"
)

const (
	tailBytes  = 24 * 1024
	chunkBytes = 3000
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: annotate <log file>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(data) > tailBytes {
		data = data[len(data)-tailBytes:]
	}
	text := strings.ToValidUTF8(string(data), "?")
	for i, part := 0, 1; i < len(text); i, part = i+chunkBytes, part+1 {
		chunk := text[i:min(i+chunkBytes, len(text))]
		fmt.Fprintf(os.Stdout, "::error title=%s (part %d)::%s\n", os.Args[1], part, escape(chunk))
	}
}

// escape encodes the characters workflow commands treat specially.
func escape(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}
