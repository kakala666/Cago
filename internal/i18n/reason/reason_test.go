// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package reason_test

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/i18n/reason"
)

var (
	en = i18n.New(i18n.English)
	zh = i18n.New(i18n.Chinese)
)

// apiError is an error as cagod sends it.
func apiError(t *testing.T, code codes.Code, msg, why string, meta map[string]string) error {
	t.Helper()
	st, err := status.New(code, msg).WithDetails(&errdetails.ErrorInfo{Reason: why, Domain: "cago.v1", Metadata: meta})
	assert.NilError(t, err)
	return st.Err()
}

// The reason codes cagod gives for invalid configurations, with the
// metadata each comes with: every one has a message of its own in both
// languages, which uses all of it.
var reasons = map[string]map[string]string{
	"machine-unreachable":                 {"machine": "work", "error": "connection refused"},
	"host-key-mismatch":                   {"machine": "work", "presented": "SHA256:abc", "pinned": "SHA256:def"},
	"session-lost":                        {"machine": "work"},
	"machine-name/empty":                  {"input": ""},
	"machine-name/invalid-char":           {"input": "a_b"},
	"machine-name/must-start-with-letter": {"input": "9a"},
	"machine-name/ends-with-hyphen":       {"input": "a-"},
	"machine-name/too-long":               {"input": "aaaa"},
	"machine-name/reserved":               {"input": "ls"},
	"identity-name/invalid-char":          {"input": "a_b"},
	"snapshot-name/too-long":              {"input": "aaaa"},
	"tool-name":                           {"input": "Bun"},
	"template-name":                       {"input": "Dev_"},
	"yaml-exclusive":                      {"field": "displayName"},
	"env-name":                            {"name": "1A"},
	"env-conflict":                        {"name": "TOKEN", "layer": "machine"},
	"proxy/empty":                         nil,
	"proxy/malformed":                     nil,
	"proxy/unsupported-scheme":            nil,
	"proxy/missing-host":                  nil,
	"proxy/invalid-host":                  nil,
	"proxy/missing-port":                  nil,
	"proxy/invalid-port":                  nil,
	"proxy/unexpected-path":               nil,
	"proxy/password-in-file":              nil,
	"egress/unknown-mode":                 {"mode": "vpn"},
	"egress/proxy-not-allowed":            {"mode": "direct"},
	"egress/proxy-required":               nil,
	"guest-path/empty":                    {"input": ""},
	"guest-path/not-absolute":             {"input": "work"},
	"guest-path/unsupported-tilde":        {"input": "~alice"},
	"guest-path/root":                     {"input": "/"},
	"host-path/empty":                     {"input": ""},
	"host-path/not-absolute":              {"input": "code"},
	"host-path/unsupported":               {"input": "//server/share"},
	"mount/duplicate":                     {"target": "/work", "other": "/work", "other-layer": "machine"},
	"mount/overlapping":                   {"target": "/work/b", "other": "/work", "other-layer": "machine"},
	"sync-mount":                          {"target": "/home", "layer": "machine"},
	"locale/language":                     {"input": "chinese"},
	"locale/timezone":                     {"input": "Asia//Shanghai"},
	"size":                                {"input": "4GB"},
	"port":                                {"input": "0"},
	"port-forward-conflict":               {"port": "8080"},
	"resources/cpus":                      {"minimum": "1"},
	"resources/memory":                    {"minimum": "1GiB"},
	"resources/disk":                      {"minimum": "10GiB"},
	"resources/disk-shrink":               {"from": "50GiB", "to": "20GiB"},
	"tool-duplicate":                      {"tool": "bun"},
	"tool-entry":                          nil,
	"idle-stop":                           {"input": "soon"},
	"unknown-tool":                        {"tool": "nope"},
	"tool-version":                        {"tool": "node", "version": "99", "available": "24, 22"},
	"tool-update":                         {"tool": "bun"},
	"tool-definition":                     {"tool": "mine", "problem": "script is required"},
	"image":                               {"input": "fancy"},
	"control-char":                        nil,
	"description":                         nil,
	"ssh-exclusive":                       nil,
	"config-syntax":                       nil,
	"config-header":                       {"apiVersion": "cago/v2", "kind": "Machine", "want-kind": "Machine"},
	"snapshot-note":                       {"snapshot": "clean", "machine": "work"},
	"storage-read-only":                   {"target": `D:\CagoData`},
	"storage-no-space":                    {"needed": "3.0 GiB", "target": `D:\CagoData`, "free": "512.0 MiB"},
	"snapshot-name-shared":                {"machine": "work", "snapshot": "twice", "count": "2", "ids": "1, 3"},
}

func TestText_EveryReasonHasAMessageInBothLanguagesWithAllItsValues(t *testing.T) {
	t.Parallel()
	for code, meta := range reasons {
		assert.Assert(t, reason.Known(code), code)
		for _, p := range []i18n.Printer{en, zh} {
			text := reason.Text(p, code, meta, "invalid configuration file: [1:1] oops", "")
			assert.Assert(t, text != "", code)
			assert.Assert(t, !strings.Contains(text, "%!"), "%s: %s", code, text)
			assert.Assert(t, !strings.Contains(text, "error."), "%s: %s", code, text)
			for k, v := range meta {
				if k == "other-layer" || k == "layer" || k == "available" && code != "tool-version" || v == "" ||
					code == "mount/duplicate" && k == "other" || code == "config-header" && k != "apiVersion" {
					continue
				}
				assert.Assert(t, strings.Contains(text, v), "%s (%s): %q lacks %s=%q", code, p.Lang(), text, k, v)
			}
		}
	}
}

func TestText_ChineseForChinese(t *testing.T) {
	t.Parallel()
	assert.Equal(t, reason.Text(zh, "env-name", map[string]string{"name": "1A"}, "", ""),
		"环境变量名“1A”无效：只能使用字母、数字和“_”，且不能以数字开头。")
	assert.Equal(t, reason.Text(zh, "machine-name/too-long", map[string]string{"input": "abc"}, "", ""),
		"机器名称“abc”无效：最多 32 个字符。")
	assert.Equal(t, reason.Text(zh, "mount/overlapping", map[string]string{
		"target": "/home/cago/.claude/skills", "other": "/home/cago/.claude", "other-layer": "identity", "identity": "team",
	}, "", ""), "挂载 /home/cago/.claude/skills 和身份 team 的挂载 /home/cago/.claude 互相嵌套，但宿主目录或访问方式不一致；嵌套的挂载必须一致。")
}

// Metadata come from what users wrote: a format verb in them stays as is.
func TestText_MetadataAreNeverAFormat(t *testing.T) {
	t.Parallel()
	got := reason.Text(en, "unknown-tool", map[string]string{"tool": "%s%d%!x"}, "", "")
	assert.Equal(t, got, "There is no tool %s%d%!x.")
	got = reason.Text(en, "machine-name/invalid-char", map[string]string{"input": "%[2]s"}, "", "")
	assert.Equal(t, got, `Invalid machine name "%[2]s": use only letters, digits and '-'.`)
}

// Regression: env-name ends in "-name" but is no Machine name.
func TestDescribe_AnEnvironmentVariableNameIsNotAMachineName(t *testing.T) {
	t.Parallel()
	err := apiError(t, codes.InvalidArgument, `invalid environment variable name "A-B"`, "env-name", map[string]string{"name": "A-B"})
	assert.Equal(t, reason.Describe(en, err, "work"),
		`Invalid environment variable name "A-B": use letters, digits and '_', not starting with a digit.`)
}

// Regression: an Identity that does not exist was described as the Machine.
func TestDescribe_AnUnknownIdentityIsNamed(t *testing.T) {
	t.Parallel()
	err := apiError(t, codes.NotFound, "identity ghost does not exist", "not-found",
		map[string]string{"field": "identity", "identity": "ghost"})
	assert.Equal(t, reason.Describe(zh, err, "work"), "identity：身份 ghost 不存在。")
	assert.Equal(t, reason.Message(zh, err, "work"), "身份 ghost 不存在。")

	// From a cagod that does not name it: its own text, not the Machine's.
	old := apiError(t, codes.NotFound, "identity ghost does not exist", "not-found", map[string]string{"field": "identity"})
	assert.Equal(t, reason.Message(en, old, "work"), "Error: identity ghost does not exist")
	// Anything else not found is what the user named.
	gone := apiError(t, codes.NotFound, "not found", "not-found", nil)
	assert.Equal(t, reason.Message(zh, gone, "work"), "work 不存在。")
}

// A Machine in the wrong status for an operation is said in a sentence of
// its own for each status, not with the status's label put in one.
func TestDescribe_MachineStateReadsAsASentence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ status, en, zh string }{
		{
			"not-created",
			"Machine x has never been started, so it has no disk to snapshot yet; start it once first.",
			"机器 x 从未启动过，还没有可以拍快照的磁盘，请先启动一次。",
		},
		{"running", "Machine x is running; stop it first.", "机器 x 正在运行，请先停止它。"},
		{"starting", "Machine x is starting; stop it once it has started.", "机器 x 正在启动，请等它启动后再停止。"},
		{"stopping", "Machine x is stopping; try again once it has stopped.", "机器 x 正在停止，请等它停止后再试。"},
		{"broken", "Machine x is broken; this needs it stopped.", "机器 x 已损坏，此操作需要机器处于停止状态。"},
		// From a newer cagod.
		{"paused", "This needs machine x to be stopped.", "此操作需要机器 x 处于停止状态。"},
	} {
		err := apiError(t, codes.FailedPrecondition, "machine x is "+tc.status, "machine-state",
			map[string]string{"machine": "x", "status": tc.status})
		assert.Equal(t, reason.Describe(en, err, "x"), tc.en)
		assert.Equal(t, reason.Describe(zh, err, "x"), tc.zh)
	}
}

// What does not exist is said by its kind, not taken for what the user
// named first: a Snapshot is no Machine.
func TestDescribe_NotFoundSaysWhatIsMissing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ kind, en, zh string }{
		{"machine", "Machine nope does not exist.", "机器 nope 不存在。"},
		{"identity", "Identity nope does not exist.", "身份 nope 不存在。"},
		{"snapshot", "Snapshot nope does not exist.", "快照 nope 不存在。"},
		{"template", "Template nope does not exist.", "模板 nope 不存在。"},
		{"tool", "Tool nope does not exist.", "工具 nope 不存在。"},
		{"secret", "Secret nope does not exist.", "机密 nope 不存在。"},
	} {
		err := apiError(t, codes.NotFound, tc.kind+" nope: not found", "not-found", map[string]string{"kind": tc.kind, "name": "nope"})
		assert.Equal(t, reason.Describe(en, err, "work"), tc.en)
		assert.Equal(t, reason.Describe(zh, err, "work"), tc.zh)
	}
	// A kind from a newer cagod: what the user named, as before.
	newer := apiError(t, codes.NotFound, "volume nope: not found", "not-found", map[string]string{"kind": "volume", "name": "nope"})
	assert.Equal(t, reason.Describe(en, newer, "work"), "work does not exist.")
}

func TestDescribe_StartsWithTheFieldForTheCLI(t *testing.T) {
	t.Parallel()
	err := apiError(t, codes.InvalidArgument, "mounts[1]: mount conflict", "mount/duplicate",
		map[string]string{"field": "mounts[1]", "target": "/work"})
	assert.Equal(t, reason.Describe(zh, err, ""), "mounts[1]：有两个挂载的目标都是 /work。")
	assert.Equal(t, reason.Message(zh, err, ""), "有两个挂载的目标都是 /work。")
}

// A proxy password left behind by a save says why, as an error would, and
// how to remove it by hand.
func TestProxyPasswordLeft(t *testing.T) {
	t.Parallel()
	store := &cagov1.Problem{Reason: "secret-store", Metadata: map[string]string{
		"check": "secret-service", "check-reason": "secret-service/missing",
	}, Message: "secret proxy/work/password: no Secret Service"}
	got := reason.ProxyPasswordLeft(zh, "work", store)
	assert.Assert(t, strings.HasPrefix(got, "机器 work 的设置已保存，但新设置不再使用的旧代理密码没能删除："), got)
	assert.Assert(t, strings.Contains(got, "Secret Service"), got)
	assert.Assert(t, strings.HasSuffix(got, "中手动删除名称含有 proxy/work/ 的条目。"), got)

	other := &cagov1.Problem{Reason: "internal", Message: "credential store, secret proxy/work/password: locked"}
	assert.Assert(t, strings.Contains(reason.ProxyPasswordLeft(en, "work", other),
		"could not be removed: credential store, secret proxy/work/password: locked Remove it by hand"))
}

// A reason code a newer cagod gives, unknown here, falls back to its own
// (English) text; so does an older cagod's code without the values a
// message needs.
func TestDescribe_FallsBackForUnknownReasons(t *testing.T) {
	t.Parallel()
	err := apiError(t, codes.InvalidArgument, "mounts[0]: something new", "mount/something-new", map[string]string{"field": "mounts[0]"})
	assert.Equal(t, reason.Describe(zh, err, ""), "配置无效：mounts[0]: something new")
	old := apiError(t, codes.InvalidArgument, "invalid resources: at least 1 CPU is required", "resources", nil)
	assert.Equal(t, reason.Describe(zh, old, ""), "配置无效：invalid resources: at least 1 CPU is required")
	// An older cagod's name codes carry no input: the subject is the name.
	name := apiError(t, codes.InvalidArgument, `invalid machine name "9a"`, "machine-name/must-start-with-letter", nil)
	assert.Equal(t, reason.Describe(zh, name, "9a"), "机器名称“9a”无效：必须以字母开头。")
}
