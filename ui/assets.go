// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

// Package ui embeds the desktop UI's frontend, as built into dist/app by
// `pnpm -C ui build`. dist/.gitkeep keeps the embedded directory non-empty,
// so Go code builds before the frontend is.
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Frontend returns the built frontend, and whether it was built.
func Frontend() (fs.FS, bool) {
	app, err := fs.Sub(dist, "dist/app")
	if err != nil {
		return nil, false
	}
	_, err = fs.Stat(app, "index.html")
	return app, err == nil
}
