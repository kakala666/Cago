// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/goccy/go-yaml"

	"github.com/kakala666/cago/internal/i18n"
)

// LanguageChoice is the UI's language as the user chose it on the settings
// page.
type LanguageChoice string

// The choices of language.
const (
	LanguageSystem  LanguageChoice = "system" // the system's language
	LanguageChinese LanguageChoice = "zh"
	LanguageEnglish LanguageChoice = "en"
)

// LangSources is what decides the UI's language besides the user's choice:
// Env, the value of CAGO_LANG, comes first, and Host, the system's
// language (a POSIX locale name such as "zh_CN.UTF-8"), last
// (docs/ARCHITECTURE.md §9).
type LangSources struct {
	Env  string
	Host string
}

// Resolve returns the UI's language, with c the user's choice: CAGO_LANG if
// it names a language, otherwise c, otherwise the system's; English if none
// is known.
func (s LangSources) Resolve(c LanguageChoice) i18n.Lang {
	if l, ok := i18n.Parse(s.Env); ok {
		return l
	}
	if l, ok := i18n.Parse(string(c)); ok {
		return l
	}
	return i18n.Detect(func(string) string { return "" }, s.Host)
}

// FromEnv reports whether CAGO_LANG decides the language, so that the
// user's choice has no effect.
func (s LangSources) FromEnv() bool {
	_, ok := i18n.Parse(s.Env)
	return ok
}

// Point is a position on the screens, in device-independent pixels.
type Point struct {
	X int `yaml:"x" json:"x"`
	Y int `yaml:"y" json:"y"`
}

// WindowBounds is the size of the UI's window and, where the program can
// know it, its position, in device-independent pixels.
type WindowBounds struct {
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
	// Position is where its top left corner is; nil on Wayland, where a
	// program can neither read nor set it.
	Position *Point `yaml:"position,omitempty"`
}

// uiYAML is ui.yaml as written.
type uiYAML struct {
	Language       LanguageChoice `yaml:"language,omitempty"`
	Window         *WindowBounds  `yaml:"window,omitempty"`
	TerminalHeight int            `yaml:"terminalHeight,omitempty"`
}

// UIPrefsFile is ui.yaml in the configuration directory: the UI's own
// preferences (its language, the size and position of its window, the
// height of the terminals' panel), which are not business state: the UI
// reads and writes it itself, and cagod never reads it
// (docs/ARCHITECTURE.md §1, §9). A file that cannot be read, or a value in
// it that cannot be used, counts as unset: it never keeps the UI from
// opening. It is safe for concurrent use.
type UIPrefsFile struct {
	path string
	mu   sync.Mutex
}

// NewUIPrefsFile returns the preferences kept in the file at path.
func NewUIPrefsFile(path string) *UIPrefsFile {
	return &UIPrefsFile{path: path}
}

// Language returns the language chosen, LanguageSystem if none.
func (f *UIPrefsFile) Language() LanguageChoice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read().Language
}

// Window returns the window's last bounds, nil if not known.
func (f *UIPrefsFile) Window() *WindowBounds {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read().Window
}

// TerminalHeight returns the terminals' panel's last height in pixels, 0 if
// not known.
func (f *UIPrefsFile) TerminalHeight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.read().TerminalHeight
}

// SetLanguage saves the language chosen.
func (f *UIPrefsFile) SetLanguage(c LanguageChoice) error {
	return f.update(func(u *uiYAML) {
		u.Language = c
		if c == LanguageSystem {
			u.Language = ""
		}
	})
}

// SetWindow saves the window's bounds.
func (f *UIPrefsFile) SetWindow(w WindowBounds) error {
	return f.update(func(u *uiYAML) { u.Window = &w })
}

// SetTerminalHeight saves the terminals' panel's height.
func (f *UIPrefsFile) SetTerminalHeight(h int) error {
	return f.update(func(u *uiYAML) { u.TerminalHeight = h })
}

// read reads the file, leaving out what cannot be used; f.mu is held.
func (f *UIPrefsFile) read() uiYAML {
	data, err := os.ReadFile(f.path)
	if err != nil {
		return uiYAML{Language: LanguageSystem}
	}
	var u uiYAML
	if yaml.Unmarshal(data, &u) != nil {
		return uiYAML{Language: LanguageSystem}
	}
	switch u.Language {
	case LanguageChinese, LanguageEnglish:
	default:
		u.Language = LanguageSystem
	}
	if w := u.Window; w != nil && (w.Width <= 0 || w.Height <= 0) {
		u.Window = nil
	}
	u.TerminalHeight = max(u.TerminalHeight, 0)
	return u
}

// update reads the file, changes it and writes it back whole, by renaming a
// new file over it, so that it is never left half written.
func (f *UIPrefsFile) update(change func(*uiYAML)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.read()
	if u.Language == LanguageSystem {
		u.Language = ""
	}
	change(&u)
	data, err := yaml.Marshal(u)
	if err != nil {
		return err
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ui-*.yaml")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), f.path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}
