// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"github.com/spf13/cobra"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// settingsCmd shows and edits Cago's global settings (settings.yaml).
func (c *cmdCtx) settingsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "settings", Short: "Show or edit Cago's global settings (image mirrors, storage)"}
	cmd.AddCommand(&cobra.Command{
		Use: "show", Short: "Show the settings, and where the images and machine disks are kept", Args: args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				s, err := client.GetSettings(c.ctx, &cagov1.GetSettingsRequest{})
				if err != nil {
					return err
				}
				c.printf(c.env.Stdout, "%s", s.GetYaml())
				// A YAML comment, so the output is still a settings file.
				c.say("settings.storage-dir", s.GetStorageDir())
				return nil
			})
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use: "edit", Short: "Edit the settings in your editor", Args: args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				doc := editedDoc{
					file:  "cago-settings-*.yaml",
					saved: c.p.T("settings.saved"), changed: c.p.T("settings.changed"),
					hint: func(err error) string {
						if code, _ := reason.Code(err); code == "storage-change" {
							return c.p.T("settings.move-storage")
						}
						return ""
					},
				}
				return c.editYAML(doc, func() (string, string, error) {
					s, err := client.GetSettings(c.ctx, &cagov1.GetSettingsRequest{})
					return s.GetYaml(), s.GetVersion(), err
				}, func(doc, version string) error {
					_, err := client.ApplySettings(c.ctx, &cagov1.ApplySettingsRequest{Yaml: doc, Version: version})
					return err
				})
			})
		},
	})
	return cmd
}
