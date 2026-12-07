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

	"github.com/kakala666/cago/internal/atomicfile"
	"github.com/kakala666/cago/internal/i18n"
)

// LanguageChoice is the UI's language as the user chose it on the settings
// page.
type LanguageChoice string

// The choices of language; LanguageSystem follows the system's.
const (
	LanguageSystem  LanguageChoice = "system"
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
// know it, its position, in device-independent pixels: its normal bounds,
// and whether it was maximised over them.
type WindowBounds struct {
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
	// Position is where its top left corner is; nil on Wayland, where a
	// program can neither read nor set it.
	Position *Point `yaml:"position,omitempty"`
	// Maximised: it is to open maximised, and go back to the bounds above
	// when it is no longer. On Wayland too, where the compositor places it.
	Maximised bool `yaml:"maximised,omitempty"`
}

// uiYAML is ui.yaml as written.
type uiYAML struct {
	Language       LanguageChoice `yaml:"language,omitempty"`
	Window         *WindowBounds  `yaml:"window,omitempty"`
	TerminalHeight int            `yaml:"terminalHeight,omitempty"`
}

// UIPrefsFile is ui.yaml in the configuration directory: the UI's own
// preferences (its language, the size and position of its window and
// whether it is maximised, the
// height of the terminals' panel), which are not business state: the UI
// reads and writes it itself, and cagod never reads it
// (docs/ARCHITECTURE.md §1, §9). A file that cannot be read, or a value in
// it that cannot be used, counts as unset: it never keeps the UI from
// opening. It is safe for concurrent use.
type UIPrefsFile struct {
	path string
	mu   sync.Mutex
}

// NewUIPrefsFile returns the preferences kept in the file at path; with path
// "", as when there is no configuration directory, they are never kept.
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
	data, err := atomicfile.ReadFile(f.path)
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
	if f.path == "" {
		return errors.New("no configuration directory to keep the UI's preferences in")
	}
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
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return atomicfile.Write(f.path, data, 0o600)
}

// Language is the UI's language and how it is decided.
type Language struct {
	// Lang is the language the UI is in, "zh" or "en".
	Lang string `json:"lang"`
	// Choice is the user's choice, which CAGO_LANG overrides.
	Choice LanguageChoice `json:"choice"`
	// FromEnv is set when CAGO_LANG decides the language, so that it
	// cannot be chosen in the UI.
	FromEnv bool `json:"fromEnv"`
}

// UIPrefs are the UI's preferences the frontend reads.
type UIPrefs struct {
	Language Language `json:"language"`
	// TerminalHeight is the terminals' panel's height in pixels, 0 if never
	// changed.
	TerminalHeight int `json:"terminalHeight"`
}

// UIPrefsService serves the UI's preferences, kept in ui.yaml.
type UIPrefsService struct {
	b      *Backend
	file   *UIPrefsFile
	langs  LangSources
	events Emitter
}

// NewUIPrefsService returns the preferences service on b, keeping them in
// file. langs decides the language with the user's choice; a switch of it is
// told through events.
func NewUIPrefsService(b *Backend, file *UIPrefsFile, langs LangSources, events Emitter) *UIPrefsService {
	return &UIPrefsService{b: b, file: file, langs: langs, events: events}
}

// Get returns the preferences.
func (s *UIPrefsService) Get() UIPrefs {
	return UIPrefs{Language: s.language(s.file.Language()), TerminalHeight: s.file.TerminalHeight()}
}

func (s *UIPrefsService) language(c LanguageChoice) Language {
	return Language{Lang: string(s.langs.Resolve(c)), Choice: c, FromEnv: s.langs.FromEnv()}
}

// SetLanguage saves the user's choice of language, for this run of the UI
// and the next ones; the command line is not affected. The Go side's texts
// switch at once, and a ReloadEvent has the frontend read again what it got
// translated. It fails when CAGO_LANG decides the language.
func (s *UIPrefsService) SetLanguage(c LanguageChoice) (Language, error) {
	switch c {
	case LanguageSystem, LanguageChinese, LanguageEnglish:
	default:
		return Language{}, &ServiceError{Code: CodeInternal, Message: s.b.printer().T("error.generic", "unknown language "+string(c))}
	}
	if s.langs.FromEnv() {
		return Language{}, &ServiceError{Code: CodeLanguageFromEnv, Message: s.b.printer().T("error.language-from-env")}
	}
	if err := s.file.SetLanguage(c); err != nil {
		return Language{}, s.b.uiError(err)
	}
	l := s.language(c)
	s.b.setLang(i18n.Lang(l.Lang))
	s.events.Emit(ReloadEvent{})
	return l, nil
}

// SetTerminalHeight saves the terminals' panel's height, in pixels.
func (s *UIPrefsService) SetTerminalHeight(height int) error {
	if err := s.file.SetTerminalHeight(max(height, 0)); err != nil {
		return s.b.uiError(err)
	}
	return nil
}
