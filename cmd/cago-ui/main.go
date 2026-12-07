// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Command cago-ui is Cago's desktop UI (Wails v3, ADR-0005). It only puts the
// pieces together: it connects to cagod, starting it if needed, decides the
// language, registers internal/ui's services and opens the window.
package main

//go:generate go tool -modfile=../../hack/tools/wails/go.mod wails3 generate bindings -d ../../ui/bindings -ts -i -silent .

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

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

	hostLanguage := ""
	if h, err := platform.DetectHost(); err == nil {
		hostLanguage = h.Language().String()
	}
	p := i18n.New(i18n.Detect(os.Getenv, hostLanguage))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	backend := ui.Connect(ctx, p, client.EnsureOptions{
		Start:   autostart.Start,
		Version: version.Version,
		PIDFile: autostart.PIDFile(),
	})

	app := application.New(application.Options{
		Name: "Cago",
		Services: []application.Service{
			application.NewService(ui.NewAppService(backend, version.Version)),
			application.NewService(ui.NewMachineService(backend)),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: func() {
			cancel()
			backend.Close()
		},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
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
