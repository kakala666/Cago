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
	"regexp"
	"strings"
)

// keyLine matches the lines that usually explain a failure.
var keyLine = regexp.MustCompile(`assertion failed|--- FAIL|panic:|cago .* -> [0-9]+|stderr: \S|"level":"(error|fatal)"|Error:`)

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
	var key []string
	for line := range strings.SplitSeq(strings.ToValidUTF8(string(data), "?"), "\n") {
		if keyLine.MatchString(line) {
			key = append(key, strings.TrimSpace(line))
		}
	}
	if len(key) > 0 {
		summary := strings.Join(key, "\n")
		if len(summary) > chunkBytes {
			summary = summary[len(summary)-chunkBytes:]
		}
		fmt.Fprintf(os.Stdout, "::error title=%s (key lines)::%s\n", os.Args[1], escape(summary))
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
