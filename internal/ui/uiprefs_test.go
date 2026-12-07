// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"gotest.tools/v3/assert"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/client"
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

func TestUIPrefsFileMaximised(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	f := ui.NewUIPrefsFile(path)
	// Closed maximised: its normal bounds, to go back to, and that it was maximised.
	w := ui.WindowBounds{Width: 1400, Height: 900, Position: &ui.Point{X: 100, Y: 50}, Maximised: true}
	assert.NilError(t, f.SetWindow(w))

	assert.DeepEqual(t, ui.NewUIPrefsFile(path).Window(), &w)
	data, err := os.ReadFile(path)
	assert.NilError(t, err)
	assert.Equal(t, string(data), `window:
  width: 1400
  height: 900
  position:
    x: 100
    "y": 50
  maximised: true
`)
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

// failedBackend is a Backend in lang on a cagod that could not be started,
// whose messages need no cagod.
func failedBackend(t *testing.T, lang i18n.Lang) *ui.Backend {
	t.Helper()
	b := ui.Connect(t.Context(), i18n.New(lang), client.EnsureOptions{
		Connect: func(context.Context) (cagov1.CagoServiceClient, func(), error) {
			return downClient{}, func() {}, nil
		},
		Start: func(context.Context) (client.Cagod, error) {
			return client.Cagod{Log: "cagod.log"}, errors.New("cagod.exe not found")
		},
	})
	t.Cleanup(b.Close)
	return b
}

func TestUIPrefsServiceGet(t *testing.T) {
	t.Parallel()
	f := ui.NewUIPrefsFile(filepath.Join(t.TempDir(), "ui.yaml"))
	assert.NilError(t, f.SetLanguage(ui.LanguageChinese))
	assert.NilError(t, f.SetTerminalHeight(320))
	s := ui.NewUIPrefsService(failedBackend(t, i18n.Chinese), f, ui.LangSources{Host: "en_US.UTF-8"}, newRecorder())
	assert.DeepEqual(t, s.Get(), ui.UIPrefs{
		Language:       ui.Language{Lang: "zh", Choice: ui.LanguageChinese},
		TerminalHeight: 320,
	})
}

func TestSetLanguage(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	b := failedBackend(t, i18n.English)
	events := newRecorder()
	s := ui.NewUIPrefsService(b, ui.NewUIPrefsFile(path), ui.LangSources{Host: "en_US.UTF-8"}, events)
	app := ui.NewAppService(b, "1.2.3")

	got, err := s.SetLanguage(ui.LanguageChinese)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.Language{Lang: "zh", Choice: ui.LanguageChinese})

	// The Go side's texts switch at once: the language the frontend reads,
	// and the messages of errors.
	assert.Equal(t, app.Info().Lang, "zh")
	st, err := app.Cagod(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, st.Problem, "无法启动 cagod：cagod.exe not found。日志：cagod.log")
	// The frontend reads again what it has, translated in the old language.
	assert.DeepEqual(t, events.next(t), ui.Event(ui.ReloadEvent{}))
	// The next run of the UI starts in it.
	assert.Equal(t, ui.NewUIPrefsFile(path).Language(), ui.LanguageChinese)

	// Following the system again.
	got, err = s.SetLanguage(ui.LanguageSystem)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, ui.Language{Lang: "en", Choice: ui.LanguageSystem})
	assert.Equal(t, app.Info().Lang, "en")
	assert.Equal(t, ui.NewUIPrefsFile(path).Language(), ui.LanguageSystem)
}

func TestSetLanguage_FromEnv(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	b := failedBackend(t, i18n.English)
	s := ui.NewUIPrefsService(b, ui.NewUIPrefsFile(path), ui.LangSources{Env: "en", Host: "zh_CN.UTF-8"}, newRecorder())
	assert.DeepEqual(t, s.Get().Language, ui.Language{Lang: "en", Choice: ui.LanguageSystem, FromEnv: true})

	_, err := s.SetLanguage(ui.LanguageChinese)
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "%v", err)
	assert.DeepEqual(t, uiErr, &ui.ServiceError{
		Code:    ui.CodeLanguageFromEnv,
		Message: "The language is set by the environment variable CAGO_LANG.",
	})
	assert.Equal(t, ui.NewAppService(b, "1.2.3").Info().Lang, "en")
	_, err = os.Stat(path)
	assert.Assert(t, errors.Is(err, os.ErrNotExist), "nothing saved")
}

func TestSetLanguage_Unknown(t *testing.T) {
	t.Parallel()
	s := ui.NewUIPrefsService(failedBackend(t, i18n.English), ui.NewUIPrefsFile(filepath.Join(t.TempDir(), "ui.yaml")), ui.LangSources{}, newRecorder())
	_, err := s.SetLanguage("fr")
	uiErr, ok := errors.AsType[*ui.ServiceError](err)
	assert.Assert(t, ok, "%v", err)
	assert.Equal(t, uiErr.Code, ui.CodeInternal)
}

// TestSetLanguage_WhileInUse switches the language while the services
// translate; run with -race.
func TestSetLanguage_WhileInUse(t *testing.T) {
	t.Parallel()
	b := failedBackend(t, i18n.English)
	s := ui.NewUIPrefsService(b, ui.NewUIPrefsFile(filepath.Join(t.TempDir(), "ui.yaml")), ui.LangSources{}, newRecorder())
	app := ui.NewAppService(b, "1.2.3")
	machines := ui.NewMachineService(b, &picker{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 50 {
			_, err := s.SetLanguage([]ui.LanguageChoice{ui.LanguageChinese, ui.LanguageEnglish}[i%2])
			assert.Check(t, err)
		}
	})
	wg.Go(func() {
		for range 50 {
			_ = app.Info()
			_, err := machines.List(t.Context())
			assert.Check(t, err != nil)
		}
	})
	wg.Wait()
}

func TestSetTerminalHeight(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ui.yaml")
	s := ui.NewUIPrefsService(failedBackend(t, i18n.English), ui.NewUIPrefsFile(path), ui.LangSources{}, newRecorder())
	assert.NilError(t, s.SetTerminalHeight(360))
	assert.Equal(t, s.Get().TerminalHeight, 360)
	assert.Equal(t, ui.NewUIPrefsFile(path).TerminalHeight(), 360)
}

func TestUIPrefsFileNowhere(t *testing.T) {
	t.Parallel()
	f := ui.NewUIPrefsFile("")
	assert.Equal(t, f.Language(), ui.LanguageSystem)
	assert.ErrorContains(t, f.SetTerminalHeight(300), "no configuration directory")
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
