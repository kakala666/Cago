// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command cago-ui is Cago's desktop UI (Wails v3, ADR-0005). It only puts the
// pieces together: it connects to cagod, starting it if needed, decides the
// language, registers internal/ui's services and events, relays cagod's events
// to the frontend and opens the window.
package main

//go:generate go tool -modfile=../../hack/tools/wails/go.mod wails3 generate bindings -d ../../ui/bindings -ts -i -silent .

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/client/autostart"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/platform"
	"github.com/kakala666/cago/internal/ui"
	"github.com/kakala666/cago/internal/version"
	frontend "github.com/kakala666/cago/ui"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cago-ui", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print version and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		_, _ = fmt.Fprintf(stdout, "cago-ui %s\n", version.Version)
		return 0
	}

	assets, built := frontend.Frontend()
	// A development build serves the frontend from Vite instead, when told
	// where it runs.
	if !built && os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		_, _ = io.WriteString(stderr, "cago-ui: the frontend is not built; run pnpm -C ui build first\n")
		return 1
	}

	// The UI's own preferences, in ui.yaml in the configuration directory;
	// without one, they are not kept.
	prefsPath := ""
	if env, err := platform.CurrentEnv(); err == nil {
		if dir, err := platform.ConfigDir(env); err == nil {
			prefsPath = filepath.Join(dir, "ui.yaml")
		}
	}
	prefs := ui.NewUIPrefsFile(prefsPath)

	hostLanguage := ""
	if h, err := platform.DetectHost(); err == nil {
		hostLanguage = h.Language().String()
	}
	langs := ui.LangSources{Env: os.Getenv("CAGO_LANG"), Host: hostLanguage}
	p := i18n.New(langs.Resolve(prefs.Language()))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	backend := ui.Connect(ctx, p, client.EnsureOptions{
		Start:   autostart.Start,
		Version: version.Version,
		PIDFile: autostart.PIDFile(),
	})

	watched := make(chan struct{})
	folders := &folderPicker{}
	events := &emitter{}
	app := application.New(application.Options{
		Name: "Cago",
		Services: []application.Service{
			application.NewService(ui.NewAppService(backend, version.Version)),
			application.NewService(ui.NewMachineService(backend, folders)),
			application.NewService(ui.NewHostCheckService(backend)),
			application.NewService(ui.NewIdentityService(backend, folders)),
			application.NewService(ui.NewSettingsService(backend, folders)),
			application.NewService(ui.NewSnapshotService(backend)),
			application.NewService(ui.NewTemplateService(backend)),
			application.NewService(ui.NewToolService(backend)),
			application.NewService(ui.NewUIPrefsService(backend, prefs, langs, events)),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: func() {
			cancel()
			<-watched
			backend.Close()
		},
	})
	events.events = app.Event
	// cagod's events reach the frontend for as long as the UI runs.
	go func() {
		defer close(watched)
		backend.Watch(ctx, events)
	}()
	folders.app = app
	// Each terminal session is a stream connection of its own;
	// *application.StreamConn is a ui.Conn.
	terminals := ui.NewTerminals(backend)
	app.HandleStream(ui.TerminalStream, func(c *application.StreamConn) { terminals.Serve(c) })
	openWindow(app, prefs, application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Cago",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 600,
		// The UI's surface colour (--surface in ui/src/kit/tokens.css), so
		// the window does not flash white while the page loads.
		BackgroundColour: application.NewRGB(0xFA, 0xF9, 0xF5),
	})
	if err := app.Run(); err != nil {
		_, _ = io.WriteString(stderr, "cago-ui: "+err.Error()+"\n")
		return 1
	}
	return 0
}

// folderPicker is ui.FolderPicker on the system's dialog, over the window
// in front.
type folderPicker struct {
	app *application.App // set once the app exists, before it runs
}

func (p *folderPicker) ChooseFolder(title, start string) (string, error) {
	d := p.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle(title).
		SetDirectory(start)
	if w := p.app.Window.Current(); w != nil {
		d.AttachToWindow(w)
	}
	return d.PromptForSingleSelection()
}

func (p *folderPicker) ChooseFile(title, start string) (string, error) {
	d := p.app.Dialog.OpenFile().
		CanChooseDirectories(false).
		CanChooseFiles(true).
		ShowHiddenFiles(true).
		SetTitle(title).
		SetDirectory(start)
	if w := p.app.Window.Current(); w != nil {
		d.AttachToWindow(w)
	}
	return d.PromptForSingleSelection()
}
