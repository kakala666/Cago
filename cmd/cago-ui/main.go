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
	os.Exit(run())
}

func run() int {
	assets, built := frontend.Frontend()
	// A development build serves the frontend from Vite instead, when told
	// where it runs.
	if !built && os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		_, _ = os.Stderr.WriteString("cago-ui: the frontend is not built; run pnpm -C ui build first\n")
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

	watched := make(chan struct{})
	app := application.New(application.Options{
		Name: "Cago",
		Services: []application.Service{
			application.NewService(ui.NewAppService(backend, version.Version)),
			application.NewService(ui.NewMachineService(backend)),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		OnShutdown: func() {
			cancel()
			<-watched
			backend.Close()
		},
	})
	// cagod's events reach the frontend for as long as the UI runs.
	go func() {
		defer close(watched)
		backend.Watch(ctx, emitter{app.Event})
	}()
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
		_, _ = os.Stderr.WriteString("cago-ui: " + err.Error() + "\n")
		return 1
	}
	return 0
}
