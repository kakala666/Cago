// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/ui"
)

func TestUIPrefsFileMissing(t *testing.T) {
	t.Parallel()
	f := ui.NewUIPrefsFile(filepath.Join(t.TempDir(), "ui.yaml"))
	assert.Equal(t, f.Language(), ui.LanguageSystem)
	assert.Assert(t, f.Window() == nil)
	assert.Equal(t, f.TerminalHeight(), 0)
}

func TestUIPrefsFileRoundTrip(t *testing.T) {
	t.Parallel()
	// The configuration directory may not exist yet.
	path := filepath.Join(t.TempDir(), "config", "ui.yaml")
	f := ui.NewUIPrefsFile(path)
	assert.NilError(t, f.SetLanguage(ui.LanguageChinese))
	assert.NilError(t, f.SetWindow(ui.WindowBounds{Width: 1400, Height: 900, Position: &ui.Point{X: -1200, Y: 40}}))
	assert.NilError(t, f.SetTerminalHeight(320))

	// Another run of the UI reads what this one wrote.
	g := ui.NewUIPrefsFile(path)
	assert.Equal(t, g.Language(), ui.LanguageChinese)
	assert.DeepEqual(t, g.Window(), &ui.WindowBounds{Width: 1400, Height: 900, Position: &ui.Point{X: -1200, Y: 40}})
	assert.Equal(t, g.TerminalHeight(), 320)

	data, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.Equal(t, string(data), `language: zh
window:
  width: 1400
  height: 900
  position:
    x: -1200
    "y": 40
terminalHeight: 320
`)
}

func TestUIPrefsFileKeepsTheRest(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	f := ui.NewUIPrefsFile(path)
	assert.NilError(t, f.SetTerminalHeight(320))
	// On Wayland, the size alone.
	assert.NilError(t, f.SetWindow(ui.WindowBounds{Width: 1000, Height: 700}))
	assert.NilError(t, f.SetLanguage(ui.LanguageSystem))

	g := ui.NewUIPrefsFile(path)
	assert.Equal(t, g.TerminalHeight(), 320)
	assert.DeepEqual(t, g.Window(), &ui.WindowBounds{Width: 1000, Height: 700})
	assert.Equal(t, g.Language(), ui.LanguageSystem)
}

func TestLanguageOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		env     string // CAGO_LANG
		choice  ui.LanguageChoice
		host    string
		want    i18n.Lang
		fromEnv bool
	}{
		{"CAGO_LANG first", "en_US.UTF-8", ui.LanguageChinese, "zh_CN.UTF-8", i18n.English, true},
		{"CAGO_LANG Chinese", "zh", ui.LanguageEnglish, "en_US.UTF-8", i18n.Chinese, true},
		{"then the choice", "", ui.LanguageChinese, "en_US.UTF-8", i18n.Chinese, false},
		{"English chosen", "", ui.LanguageEnglish, "zh_CN.UTF-8", i18n.English, false},
		{"then the system", "", ui.LanguageSystem, "zh_CN.UTF-8", i18n.Chinese, false},
		{"system English", "", ui.LanguageSystem, "en_GB.UTF-8", i18n.English, false},
		{"English when unknown", "", ui.LanguageSystem, "", i18n.English, false},
		// A CAGO_LANG of neither language is no choice, as for the CLI.
		{"CAGO_LANG of another language", "fr_FR.UTF-8", ui.LanguageChinese, "en_US.UTF-8", i18n.Chinese, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := ui.LangSources{Env: tc.env, Host: tc.host}
			assert.Equal(t, s.Resolve(tc.choice), tc.want)
			assert.Equal(t, s.FromEnv(), tc.fromEnv)
		})
	}
}

func TestUIPrefsFileUnreadable(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"not YAML":         "language: [zh\n",
		"unknown language": "language: fr\nterminalHeight: 300\n",
		"bad window":       "window:\n  width: -5\n  height: 700\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "ui.yaml")
			assert.NilError(t, os.WriteFile(path, []byte(text), 0o600))
			// A file edited by hand never keeps the UI from opening: what
			// it cannot use is as if unset.
			f := ui.NewUIPrefsFile(path)
			assert.Equal(t, f.Language(), ui.LanguageSystem)
			assert.Assert(t, f.Window() == nil)
		})
	}
}
