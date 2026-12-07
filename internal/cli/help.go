// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// localizeHelp puts the help of root and every command under it in the
// CLI's language (docs/ARCHITECTURE.md §9): each command's description,
// long description and example, each flag's description, and cobra's own
// words: its help and completion commands, the help flag and the headings
// of the usage.
//
// The texts are in internal/i18n under "cli." and the command's path:
// "cli.snapshot.create" is the description of `cago snapshot create`,
// ".long" and ".example" added its long description and example, and
// ".flag.<name>" its flags'. A flag no command describes so has the
// description under "cli.flag.<name>", the same for every command.
func (c *cmdCtx) localizeHelp(root *cobra.Command) {
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	root.SetUsageTemplate(c.usageTemplate())
	var walk func(cmd *cobra.Command, key string)
	walk = func(cmd *cobra.Command, key string) {
		cmd.Short = c.p.Raw(key)
		cmd.Long = c.p.Raw(key + ".long")
		cmd.Example = c.p.Raw(key + ".example")
		cmd.InitDefaultHelpFlag()
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			switch {
			case f.Name == "help":
				f.Usage = c.p.T("cli.flag.help", cmd.CommandPath())
			case c.p.Raw(key+".flag."+f.Name) != "":
				f.Usage = c.p.Raw(key + ".flag." + f.Name)
			default:
				f.Usage = c.p.Raw("cli.flag." + f.Name)
			}
		})
		for _, sub := range cmd.Commands() {
			walk(sub, key+"."+sub.Name())
		}
	}
	walk(root, "cli")
}

// usageTemplate is cobra's usage template with its headings in the CLI's
// language. Cago puts its commands in no groups.
func (c *cmdCtx) usageTemplate() string {
	return strings.NewReplacer(
		"<usage>", c.p.T("usage.usage"),
		"<aliases>", c.p.T("usage.aliases"),
		"<examples>", c.p.T("usage.examples"),
		"<commands>", c.p.T("usage.commands"),
		"<flags>", c.p.T("usage.flags"),
		"<global-flags>", c.p.T("usage.global-flags"),
		"<topics>", c.p.T("usage.topics"),
		"<more>", c.p.T("usage.more", "{{.CommandPath}}"),
	).Replace(`<usage>{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

<aliases>
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

<examples>
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

<commands>{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

<flags>
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

<global-flags>
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasHelpSubCommands}}

<topics>{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{rpad .CommandPath .CommandPathPadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

<more>{{end}}
`)
}
