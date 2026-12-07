// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/cli"
	"github.com/kakala666/cago/internal/i18n"
)

// helpWords are the headings of `cago ... --help` in each language.
var helpWords = map[i18n.Lang]struct{ commands, flags, globalFlags, more string }{
	i18n.English: {"Available Commands:", "Flags:", "Global Flags:", `Use "cago [command] --help" for more information about a command.`},
	i18n.Chinese: {"可用命令：", "选项：", "全局选项：", `用 "cago [command] --help" 查看命令的详细说明。`},
}

// Every command `cago ... --help` lists says what it does, and every flag
// what it means, in every command group and in both languages, cobra's own
// help and completion commands included: a subcommand listed bare leaves
// the user guessing.
func TestHelp_EveryCommandAndFlagIsDescribed(t *testing.T) {
	t.Parallel()
	for lang, words := range helpWords {
		groups := [][]string{nil}
		for len(groups) > 0 {
			path := groups[0]
			groups = groups[1:]
			out := help(t, lang, path)
			for _, line := range section(out, words.flags) {
				assert.Check(t, flagDescribed(line), "%s: a flag of cago %s is not described: %q", lang, strings.Join(path, " "), line)
			}
			for _, line := range section(out, words.globalFlags) {
				assert.Check(t, flagDescribed(line), "%s: a flag of cago %s is not described: %q", lang, strings.Join(path, " "), line)
			}
			for _, sub := range section(out, words.commands) {
				name, short, _ := strings.Cut(sub, " ")
				full := strings.Join(append(append([]string{}, path...), name), " ")
				assert.Check(t, strings.TrimSpace(short) != "", "%s: cago %s has no description in `cago %s --help`", lang, full, strings.Join(path, " "))
				groups = append(groups, append(append([]string{}, path...), name))
			}
		}
	}
}

// The help is in the user's language, cobra's own words included.
func TestHelp_FollowsTheLanguage(t *testing.T) {
	t.Parallel()
	out := help(t, i18n.Chinese, nil)
	assert.Assert(t, strings.HasPrefix(out, "给 AI 编程工具用的隔离 Linux 机器"), out)
	for _, want := range []string{
		"用法：\n  cago [command]",
		"可用命令：",
		"  create      创建机器（虚拟机在第一次启动时创建）",
		"  completion  生成指定 shell 的自动补全脚本",
		"  help        查看任意命令的帮助",
		"--help[=true|false]   查看 cago 的帮助",
		`用 "cago [command] --help" 查看命令的详细说明。`,
	} {
		assert.Assert(t, strings.Contains(out, want), "no %q in:\n%s", want, out)
	}
	out = help(t, i18n.Chinese, []string{"secret", "set"})
	assert.Assert(t, strings.Contains(out, "全局选项：\n      --identity[=true|false]   所有者是身份，不是机器"), out)
	out = help(t, i18n.Chinese, []string{"completion", "bash"})
	assert.Assert(t, strings.HasPrefix(out, "生成 bash 的自动补全脚本。"), out)
	assert.Assert(t, strings.Contains(out, "source <(cago completion bash)"), out)
	assert.Assert(t, strings.Contains(out, "--no-descriptions[=true|false]   补全时不显示说明"), out)

	out = help(t, i18n.English, []string{"snapshot"})
	for _, want := range []string{"Usage:\n  cago snapshot [command]", "Available Commands:", "  restore     Roll a stopped machine's disk back"} {
		assert.Assert(t, strings.Contains(out, want), "no %q in:\n%s", want, out)
	}
}

// help is `cago <path> --help` in lang.
func help(t *testing.T, lang i18n.Lang, path []string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.Env{
		Args:   append(append([]string{}, path...), "--help"),
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
		Lang:   lang,
	})
	assert.Equal(t, code, 0, "cago %s --help: %s", strings.Join(path, " "), stderr.String())
	return stdout.String()
}

// section returns the lines under heading in a help, trimmed.
func section(help, heading string) []string {
	_, after, ok := strings.Cut(help, heading+"\n")
	if !ok {
		return nil
	}
	block, _, _ := strings.Cut(after, "\n\n")
	var out []string
	for line := range strings.SplitSeq(block, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// flagDescribed reports whether a flag's line in a help, such as
// "-t, --template string   template to create the machine from", has a
// description after its names and type.
func flagDescribed(line string) bool {
	_, desc, ok := strings.Cut(line, "   ")
	return ok && strings.TrimSpace(desc) != ""
}
