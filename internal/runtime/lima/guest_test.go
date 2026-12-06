// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/limatype"
	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/domain"
	"github.com/kakala666/cago/internal/sshagent"
)

func TestStatusFromLima(t *testing.T) {
	t.Parallel()
	for in, want := range map[limatype.Status]app.Status{
		limatype.StatusRunning:       app.StatusRunning,
		limatype.StatusStopped:       app.StatusStopped,
		limatype.StatusBroken:        app.StatusBroken,
		limatype.StatusUninitialized: app.StatusBroken,
		limatype.StatusUnknown:       app.StatusBroken,
	} {
		assert.Equal(t, statusFromLima(in), want, in)
	}
}

// Lima's graceful stop once blocked past its own deadline; the runtime must
// get control back regardless, to stop the VM forcibly and release the
// Machine's lock.
func TestWithin(t *testing.T) {
	t.Parallel()
	assert.NilError(t, within(t.Context(), time.Second, func(context.Context) error { return nil }))
	assert.ErrorContains(t, within(t.Context(), time.Second, func(context.Context) error { return errors.New("boom") }), "boom")

	start := time.Now()
	block := make(chan struct{})
	defer close(block)
	err := within(t.Context(), 50*time.Millisecond, func(context.Context) error {
		<-block // ignores its context
		return nil
	})
	assert.Assert(t, errors.Is(err, context.DeadlineExceeded), "%v", err)
	assert.Assert(t, time.Since(start) < 5*time.Second)
}

func TestAgentConfig(t *testing.T) {
	t.Parallel()
	key, err := domain.ParseHostPath(`C:\Users\me\.ssh\id_ed25519`)
	assert.NilError(t, err)
	got := agentConfig(domain.SSHConfig{Keys: []domain.HostPath{key}})
	assert.DeepEqual(t, got, sshagent.Config{Keys: []string{key.String()}})
	assert.Assert(t, hasAgent(got))
	assert.Assert(t, hasAgent(agentConfig(domain.SSHConfig{HostAgent: true})))
	assert.Assert(t, !hasAgent(agentConfig(domain.SSHConfig{})))
}

func TestStartable(t *testing.T) {
	t.Parallel()
	assert.NilError(t, startable(&limatype.Instance{Status: limatype.StatusStopped}))

	// A broken instance is not started over: Lima would refuse with a
	// misleading "seems running", and the reason it is broken would be lost.
	broken := &limatype.Instance{
		Name:   "work",
		Status: limatype.StatusBroken,
		Errors: []error{errors.New("host agent is running but driver is not")},
	}
	err := startable(broken)
	assert.ErrorContains(t, err, "work")
	assert.ErrorContains(t, err, "host agent is running but driver is not")
}

func TestRemoteScript(t *testing.T) {
	t.Parallel()
	ws, err := domain.ParseGuestPath("/work/my app")
	assert.NilError(t, err)
	const prefix = "cd '/work/my app' || cd ~; " +
		"if [ -r /run/cago/secrets.env ]; then set -a; . /run/cago/secrets.env; set +a; fi; "

	assert.Equal(t, remoteScript(ws, nil), prefix+"exec bash -l", "no command: an interactive login shell")

	args := []string{"claude", "--model", `it's "$HOME" \ ok`}
	script := remoteScript(ws, args)
	rest, ok := strings.CutPrefix(script, prefix)
	assert.Assert(t, ok, script)
	words := shellWords(t, rest)
	assert.DeepEqual(t, words[:4], []string{"exec", "bash", "-l", "-c"})
	assert.Equal(t, len(words), 5)
	// The -c command line splits back into the exact arguments.
	assert.DeepEqual(t, shellWords(t, words[4]), args)
}

func TestWireCommand(t *testing.T) {
	t.Parallel()
	script := `cd '/work/my app' || cd ~; exec bash -l -c 'printf "%s\n" "it'"'"'s \ $HOME"'`
	wire := wireCommand(script)

	// Windows argv parsers (MSVC and Cygwin/MSYS ssh clients) rewrite quotes
	// and backslashes, so the command line must contain neither.
	for _, c := range wire {
		ok := c == ' ' || strings.ContainsRune(";=$()|+/-", c) ||
			('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
		assert.Assert(t, ok, "unsafe character %q in %q", c, wire)
	}

	// It is: set -f;IFS=;eval $(echo <base64>|base64 -d)
	const head, tail = "set -f;IFS=;eval $(echo ", "|base64 -d)"
	payload, ok := strings.CutPrefix(wire, head)
	assert.Assert(t, ok, wire)
	payload, ok = strings.CutSuffix(payload, tail)
	assert.Assert(t, ok, wire)
	decoded, err := base64.StdEncoding.DecodeString(payload)
	assert.NilError(t, err)
	// The decoded text first restores word splitting and globbing.
	assert.Equal(t, string(decoded), "unset IFS;set +f;"+script)
}

func TestSecretsEnvFile(t *testing.T) {
	t.Parallel()
	secrets := map[string]string{
		"B_TOKEN":   "plain",
		"A_TRICKY":  "it's $NOT \"expanded\"\nsecond line \\ end",
		"EMPTY_ONE": "",
	}
	words := shellWords(t, string(secretsEnvFile(secrets)))
	assert.Equal(t, len(words), 3)
	got := map[string]string{}
	var order []string
	for _, w := range words {
		name, value, ok := strings.Cut(w, "=")
		assert.Assert(t, ok, w)
		got[name] = value
		order = append(order, name)
	}
	assert.DeepEqual(t, got, secrets)
	assert.DeepEqual(t, order, []string{"A_TRICKY", "B_TOKEN", "EMPTY_ONE"}) // sorted
}

// shellWords splits s into words the way a POSIX shell does for quoting:
// single quotes keep everything literally, double quotes honour \" \\ \$ \`,
// a backslash outside quotes escapes the next character, and unquoted
// blanks and newlines separate words. It is the test's independent oracle.
func shellWords(t *testing.T, s string) []string {
	t.Helper()
	var words []string
	var cur strings.Builder
	inWord := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			assert.Assert(t, j >= 0, "unterminated single quote in %q", s)
			cur.WriteString(s[i+1 : i+1+j])
			i += j + 1
			inWord = true
		case c == '"':
			i++
			for ; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 {
					i++
				}
				cur.WriteByte(s[i])
			}
			assert.Assert(t, i < len(s), "unterminated double quote in %q", s)
			inWord = true
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			inWord = true
		case c == ' ' || c == '\t' || c == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}
