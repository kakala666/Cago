// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/cli/table"
	"github.com/kakala666/cago/internal/hostsetup"
	"github.com/kakala666/cago/internal/i18n"
	"github.com/kakala666/cago/internal/i18n/reason"
)

func (c *cmdCtx) createCmd() *cobra.Command {
	var template, identity, displayName string
	cmd := &cobra.Command{
		Use:   "create NAME",
		Short: "Create a machine (its VM is created on first start)",
		Args:  args(cobra.ExactArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			return c.call(a[0], func(client cagov1.CagoServiceClient) error {
				resp, err := client.CreateMachine(c.ctx, &cagov1.CreateMachineRequest{
					Name: a[0], Template: template, Identity: identity, DisplayName: displayName,
				})
				if err != nil {
					return err
				}
				c.say("machine.created", resp.GetMachine().GetName())
				return nil
			})
		},
	}
	cmd.Flags().StringVarP(&template, "template", "t", "", "template to create the machine from")
	cmd.Flags().StringVarP(&identity, "identity", "i", "", "identity to bind")
	cmd.Flags().StringVar(&displayName, "display-name", "", "name shown in the UI")
	return cmd
}

func (c *cmdCtx) listCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List machines",
		Args:    args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				resp, err := client.ListMachines(c.ctx, &cagov1.ListMachinesRequest{})
				if err != nil {
					return err
				}
				w := c.table("machines.header")
				for _, m := range resp.GetMachines() {
					w.Row(m.GetName(), c.status(m.GetStatus()),
						dash(m.GetIdentity()), fmt.Sprint(m.GetCpus()), m.GetMemory(), m.GetDisk(), m.GetEgressMode())
				}
				_ = w.Flush()
				c.problems(resp.GetProblems())
				return nil
			})
		},
	}
}

func (c *cmdCtx) startCmd() *cobra.Command {
	return c.simple("start NAME", "Start a machine", func(client cagov1.CagoServiceClient, name string) error {
		err := c.watching(client, name, cagov1.MachineState_MACHINE_STATE_RUNNING, func() error {
			_, err := client.StartMachine(c.ctx, &cagov1.StartMachineRequest{Name: name})
			return err
		})
		if err != nil {
			return err
		}
		c.say("machine.started", name)
		return nil
	})
}

func (c *cmdCtx) stopCmd() *cobra.Command {
	return c.simple("stop NAME", "Stop a machine", func(client cagov1.CagoServiceClient, name string) error {
		err := c.watching(client, name, cagov1.MachineState_MACHINE_STATE_STOPPED, func() error {
			_, err := client.StopMachine(c.ctx, &cagov1.StopMachineRequest{Name: name})
			return err
		})
		if err != nil {
			return err
		}
		c.say("machine.stopped", name)
		return nil
	})
}

func (c *cmdCtx) portsCmd() *cobra.Command {
	return c.simple("ports NAME", "List a running machine's port forwards: where each listens on the host", func(client cagov1.CagoServiceClient, name string) error {
		resp, err := client.ListPorts(c.ctx, &cagov1.ListPortsRequest{Machine: name})
		if err != nil {
			return err
		}
		w := c.table("ports.header")
		for _, p := range resp.GetPorts() {
			host := p.GetHostAddress()
			if e := p.GetError(); e != "" {
				host += "  " + c.p.T("ports.failed", e)
			}
			w.Row(p.GetProtocol(), p.GetGuestAddress(), host)
		}
		return w.Flush()
	})
}

func (c *cmdCtx) syncCmd() *cobra.Command {
	return c.simple("sync NAME", "Show the sync of a running machine's synced mounts: their state and any conflicts", func(client cagov1.CagoServiceClient, name string) error {
		resp, err := client.GetMountSync(c.ctx, &cagov1.GetMountSyncRequest{Machine: name})
		if err != nil {
			return err
		}
		if len(resp.GetMounts()) == 0 {
			c.say("sync.none", name)
			return nil
		}
		for i, m := range resp.GetMounts() {
			if i > 0 {
				c.printf(c.env.Stdout, "\n")
			}
			c.say("sync.state", m.GetTarget(), m.GetState())
			if p := m.GetProgress(); p != "" {
				c.say("sync.progress", p)
			}
			if e := m.GetError(); e != "" {
				c.say("sync.error", e)
			}
			for _, list := range []struct {
				key   string
				paths []string
			}{{"sync.conflicts", m.GetConflicts()}, {"sync.problems", m.GetProblems()}} {
				if len(list.paths) == 0 {
					continue
				}
				c.say(list.key)
				for _, p := range list.paths {
					c.printf(c.env.Stdout, "  %s\n", p)
				}
			}
		}
		return nil
	})
}

func (c *cmdCtx) deleteCmd() *cobra.Command {
	cmd := c.simple("rm NAME", "Delete a machine, its VM and its secrets", func(client cagov1.CagoServiceClient, name string) error {
		if _, err := client.DeleteMachine(c.ctx, &cagov1.DeleteMachineRequest{Name: name}); err != nil {
			return err
		}
		c.say("machine.deleted", name)
		return nil
	})
	cmd.Aliases = []string{"delete"}
	return cmd
}

func (c *cmdCtx) editCmd() *cobra.Command {
	var identity bool
	cmd := &cobra.Command{
		Use:   "edit NAME",
		Short: "Edit a machine's (or, with --identity, an identity's) configuration in your editor",
		Args:  args(cobra.ExactArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			return c.call(a[0], func(client cagov1.CagoServiceClient) error {
				doc := c.editedConfig(a[0])
				if identity {
					return c.editYAML(doc, func() (string, string, error) {
						r, err := client.GetIdentityConfig(c.ctx, &cagov1.GetIdentityConfigRequest{Name: a[0]})
						return r.GetYaml(), r.GetVersion(), err
					}, func(doc, version string) error {
						_, err := client.ApplyIdentityConfig(c.ctx, &cagov1.ApplyIdentityConfigRequest{Yaml: doc, Version: version})
						return err
					})
				}
				return c.editYAML(doc, func() (string, string, error) {
					r, err := client.GetMachineConfig(c.ctx, &cagov1.GetMachineConfigRequest{Name: a[0]})
					return r.GetYaml(), r.GetVersion(), err
				}, func(doc, version string) error {
					resp, err := client.ApplyMachineConfig(c.ctx, &cagov1.ApplyMachineConfigRequest{Yaml: doc, Version: version})
					if left := resp.GetProxyPasswordLeft(); err == nil && left != nil {
						c.printf(c.env.Stderr, "%s\n", reason.ProxyPasswordLeft(c.p, a[0], left))
					}
					return err
				})
			})
		},
	}
	cmd.Flags().BoolVar(&identity, "identity", false, "edit an identity instead of a machine")
	return cmd
}

// editedDoc describes a document the user edits with editYAML.
type editedDoc struct {
	file    string // the name of the temporary file, as for os.CreateTemp
	subject string // what the user named, for the error messages
	saved   string // the message once it is saved
	changed string // the message when it was changed meanwhile
	// hint, if set, adds advice to the message of an error applying it;
	// "" for none.
	hint func(err error) string
}

// editedConfig is a Machine's or an Identity's configuration.
func (c *cmdCtx) editedConfig(name string) editedDoc {
	return editedDoc{
		file: "cago-" + name + "-*.yaml", subject: name,
		saved: c.p.T("config.saved", name), changed: c.p.T("config.changed", name),
	}
}

// editYAML fetches a document and its version, lets the user edit it and
// applies the result at that version: cagod refuses it if the document
// changed meanwhile. If applying fails, the edited file is kept and its path
// printed.
func (c *cmdCtx) editYAML(e editedDoc, get func() (doc, version string, err error), apply func(doc, version string) error) error {
	doc, version, err := get()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", e.file)
	if err != nil {
		return err
	}
	path := f.Name()
	_, werr := f.WriteString(doc)
	if cerr := f.Close(); werr != nil || cerr != nil {
		return werr
	}
	if err := c.env.Edit(path); err != nil {
		return err
	}
	edited, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.Equal(edited, []byte(doc)) {
		os.Remove(path)
		c.say("config.unchanged")
		return nil
	}
	if err := apply(string(edited), version); err != nil {
		if code, _ := reason.Code(err); code == "config-changed" {
			c.printf(c.env.Stderr, "%s\n", e.changed)
			c.code = exitError
		} else {
			c.fail(err, e.subject)
		}
		if e.hint != nil {
			if hint := e.hint(err); hint != "" {
				c.printf(c.env.Stderr, "%s\n", hint)
			}
		}
		c.say("config.kept", path)
		return nil
	}
	os.Remove(path)
	c.printf(c.env.Stdout, "%s\n", e.saved)
	return nil
}

func (c *cmdCtx) runCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run MACHINE -- COMMAND [ARGS...]",
		Short: "Run a command in a machine (the unambiguous form of `cago MACHINE COMMAND`)",
		Args:  args(cobra.MinimumNArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			c.code = c.exec(a[0], a[1:])
			return nil
		},
	}
}

func (c *cmdCtx) shellCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "shell MACHINE",
		Short: "Open a shell in a machine",
		Args:  args(cobra.ExactArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			c.code = c.exec(a[0], nil)
			return nil
		},
	}
}

func (c *cmdCtx) snapshotCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "snapshot", Short: "Manage snapshots of a stopped machine"}
	cmd.AddCommand(
		&cobra.Command{
			Use: "ls MACHINE", Aliases: []string{"list"}, Short: "List a machine's snapshots, with their notes", Args: args(cobra.ExactArgs(1)),
			RunE: func(_ *cobra.Command, a []string) error {
				return c.call(a[0], func(client cagov1.CagoServiceClient) error {
					resp, err := client.ListSnapshots(c.ctx, &cagov1.ListSnapshotsRequest{Machine: a[0]})
					if err != nil {
						return err
					}
					w := c.table("snapshots.header")
					for _, s := range resp.GetSnapshots() {
						created := "-"
						if s.GetCreatedUnix() != 0 {
							created = time.Unix(s.GetCreatedUnix(), 0).Format(time.DateTime)
						}
						note := s.GetNote()
						if note == "" {
							note = "-"
						}
						w.Row(s.GetName(), created, note)
					}
					return w.Flush()
				})
			},
		},
		c.snapshotCreateCmd(),
		c.snapshotOp("restore", "Roll a stopped machine's disk back to a snapshot (what changed since is lost; mounted host directories are not)", "snapshot.restored", func(client cagov1.CagoServiceClient, m, s string) error {
			_, err := client.RestoreSnapshot(c.ctx, &cagov1.RestoreSnapshotRequest{Machine: m, Snapshot: s})
			return err
		}),
		c.snapshotOp("rm", "Delete a snapshot of a stopped machine", "snapshot.deleted", func(client cagov1.CagoServiceClient, m, s string) error {
			_, err := client.DeleteSnapshot(c.ctx, &cagov1.DeleteSnapshotRequest{Machine: m, Snapshot: s})
			return err
		}),
	)
	return cmd
}

func (c *cmdCtx) snapshotCreateCmd() *cobra.Command {
	var note string
	cmd := c.snapshotOp("create", "Take a snapshot of a stopped machine's disk, optionally with a note", "snapshot.created", func(client cagov1.CagoServiceClient, m, s string) error {
		resp, err := client.CreateSnapshot(c.ctx, &cagov1.CreateSnapshotRequest{Machine: m, Snapshot: s, Note: note})
		if err == nil && strings.TrimSpace(note) != "" && resp.GetSnapshot() == nil {
			// A cagod older than notes took the Snapshot without it.
			c.printf(c.env.Stderr, "%s\n", c.p.T("snapshot.note-ignored"))
		}
		return err
	})
	cmd.Flags().StringVar(&note, "note", "", "a note about the snapshot, on one line")
	return cmd
}

func (c *cmdCtx) snapshotOp(use, short, done string, op func(cagov1.CagoServiceClient, string, string) error) *cobra.Command {
	return &cobra.Command{
		Use: use + " MACHINE SNAPSHOT", Short: short, Args: args(cobra.ExactArgs(2)),
		RunE: func(_ *cobra.Command, a []string) error {
			return c.call(a[0], func(client cagov1.CagoServiceClient) error {
				if err := op(client, a[0], a[1]); err != nil {
					return err
				}
				c.say(done, a[1])
				return nil
			})
		},
	}
}

func (c *cmdCtx) identityCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "identity", Short: "Manage identities (accounts, keys and configuration brought into machines)"}
	cmd.AddCommand(
		&cobra.Command{
			Use: "ls", Aliases: []string{"list"}, Short: "List identities", Args: args(cobra.NoArgs),
			RunE: func(*cobra.Command, []string) error {
				return c.call("", func(client cagov1.CagoServiceClient) error {
					resp, err := client.ListIdentities(c.ctx, &cagov1.ListIdentitiesRequest{})
					if err != nil {
						return err
					}
					w := c.table("identities.header")
					for _, id := range resp.GetIdentities() {
						w.Row(id.GetName(), dash(id.GetDescription()), dash(strings.Join(id.GetSecrets(), ",")), fmt.Sprint(id.GetMounts()))
					}
					_ = w.Flush()
					c.problems(resp.GetProblems())
					return nil
				})
			},
		},
		c.simple("create NAME", "Create an identity", func(client cagov1.CagoServiceClient, name string) error {
			if _, err := client.CreateIdentity(c.ctx, &cagov1.CreateIdentityRequest{Name: name}); err != nil {
				return err
			}
			c.say("identity.created", name)
			return nil
		}),
		c.simple("rm NAME", "Delete an unused identity and its secrets", func(client cagov1.CagoServiceClient, name string) error {
			if _, err := client.DeleteIdentity(c.ctx, &cagov1.DeleteIdentityRequest{Name: name}); err != nil {
				return err
			}
			c.say("identity.deleted", name)
			return nil
		}),
	)
	return cmd
}

func (c *cmdCtx) secretCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "secret", Short: "Manage secrets kept in the host credential store"}
	var identity, proxy bool
	// With --proxy the only argument is the Machine, and the secret is its
	// proxy's password.
	secretArgs := func(cmd *cobra.Command, a []string) error {
		if identity && proxy {
			return &usageError{msg: c.p.T("secret.proxy-or-identity")}
		}
		if proxy {
			return args(cobra.ExactArgs(1))(cmd, a)
		}
		return args(cobra.ExactArgs(2))(cmd, a)
	}
	name := func(a []string) string {
		if proxy {
			return c.p.T("secret.proxy-password")
		}
		return a[1]
	}
	secretScope := func(owner string) *cagov1.SecretScope {
		if proxy {
			return &cagov1.SecretScope{Owner: &cagov1.SecretScope_Proxy{Proxy: owner}}
		}
		return scope(owner, identity)
	}
	set := &cobra.Command{
		Use:   "set OWNER NAME | set --proxy MACHINE",
		Short: "Set a secret of a machine (or, with --identity, an identity; with --proxy, a machine's proxy password); the value is read from the terminal or stdin",
		Args: func(cmd *cobra.Command, a []string) error {
			if !proxy && len(a) > 2 {
				return &usageError{msg: c.p.T("secret.no-arg")}
			}
			return secretArgs(cmd, a)
		},
		RunE: func(_ *cobra.Command, a []string) error {
			value, err := c.readSecret(name(a))
			if err != nil {
				c.fail(err, name(a))
				return nil
			}
			return c.call(a[0], func(client cagov1.CagoServiceClient) error {
				req := &cagov1.SetSecretRequest{Scope: secretScope(a[0]), Value: value}
				if !proxy {
					req.Name = a[1]
				}
				if _, err := client.SetSecret(c.ctx, req); err != nil {
					return err
				}
				c.say("secret.saved", name(a))
				return nil
			})
		},
	}
	rm := &cobra.Command{
		Use:   "rm OWNER NAME | rm --proxy MACHINE",
		Short: "Delete a secret of a machine (or, with --identity, an identity; with --proxy, a machine's proxy password)",
		Args:  secretArgs,
		RunE: func(_ *cobra.Command, a []string) error {
			return c.call(a[0], func(client cagov1.CagoServiceClient) error {
				req := &cagov1.DeleteSecretRequest{Scope: secretScope(a[0])}
				if !proxy {
					req.Name = a[1]
				}
				if _, err := client.DeleteSecret(c.ctx, req); err != nil {
					return err
				}
				c.say("secret.deleted", name(a))
				return nil
			})
		},
	}
	cmd.PersistentFlags().BoolVar(&identity, "identity", false, "the owner is an identity, not a machine")
	cmd.PersistentFlags().BoolVar(&proxy, "proxy", false, "the password of the machine's proxy (kept on the host only, never given to the machine)")
	cmd.AddCommand(set, rm)
	return cmd
}

// readSecret reads a value without echo from the terminal, or from stdin.
func (c *cmdCtx) readSecret(name string) (string, error) {
	if c.env.ReadSecret != nil {
		return c.env.ReadSecret(c.p.T("secret.prompt", name))
	}
	data, err := io.ReadAll(c.env.Stdin)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

func scope(owner string, identity bool) *cagov1.SecretScope {
	if identity {
		return &cagov1.SecretScope{Owner: &cagov1.SecretScope_Identity{Identity: owner}}
	}
	return &cagov1.SecretScope{Owner: &cagov1.SecretScope_Machine{Machine: owner}}
}

// setupCmd does the host's one-time setup, which needs an administrator; it
// runs here, not in cagod, which runs as the user.
func (c *cmdCtx) setupCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Set the host up for Cago, once, as an administrator (sudo cago setup)",
		Args:  args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			done, err := hostsetup.Setup(hostsetup.Options{
				GOOS: runtime.GOOS, Root: "/", Virtiofsd: filepath.Join(filepath.Dir(exe), "virtiofsd"),
				Run: func(name string, args ...string) error {
					cmd := exec.CommandContext(c.ctx, name, args...)
					cmd.Stdout, cmd.Stderr = c.env.Stderr, c.env.Stderr
					return cmd.Run()
				},
			})
			if err != nil {
				return fmt.Errorf("%w (run it as root: sudo cago setup)", err)
			}
			if len(done) == 0 {
				c.say("setup.none")
			}
			for _, d := range done {
				c.say("setup.done", d)
			}
			return nil
		},
	}
}

func (c *cmdCtx) storageCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "storage", Short: "Manage where the images and machine disks are kept"}
	cmd.AddCommand(&cobra.Command{
		Use:   "move DIR",
		Short: "Move the images and machine disks to DIR (all machines must be stopped)",
		Args:  args(cobra.ExactArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			dir, err := filepath.Abs(a[0])
			if err != nil {
				return err
			}
			return c.call("", func(client cagov1.CagoServiceClient) error {
				if _, err := client.MoveStorage(c.ctx, &cagov1.MoveStorageRequest{Dir: dir}); err != nil {
					return err
				}
				c.say("storage.moved", dir)
				return nil
			})
		},
	})
	return cmd
}

func (c *cmdCtx) templateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "template", Short: "List templates"}
	cmd.AddCommand(&cobra.Command{
		Use: "ls", Aliases: []string{"list"}, Short: "List the built-in and your own templates", Args: args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				resp, err := client.ListTemplates(c.ctx, &cagov1.ListTemplatesRequest{})
				if err != nil {
					return err
				}
				w := c.table("templates.header")
				for _, t := range resp.GetTemplates() {
					w.Row(t.GetName(), c.source(t.GetBuiltIn()), dash(strings.Join(t.GetTools(), ",")),
						c.description(t.GetDescription(), t.GetDescriptionZh()))
				}
				_ = w.Flush()
				c.problems(resp.GetProblems())
				return nil
			})
		},
	})
	return cmd
}

func (c *cmdCtx) toolCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "tool", Short: "List the tools machines can install"}
	cmd.AddCommand(&cobra.Command{
		Use: "ls", Aliases: []string{"list"}, Short: "List the tools machines can install", Args: args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				resp, err := client.ListTools(c.ctx, &cagov1.ListToolsRequest{})
				if err != nil {
					return err
				}
				w := c.table("tools.header")
				for _, t := range resp.GetTools() {
					def := ""
					if t.GetDefault() {
						def = "*"
					}
					w.Row(t.GetName()+def, c.source(t.GetBuiltIn()),
						dash(strings.Join(t.GetVersions(), ",")), dash(strings.Join(t.GetRequires(), ",")),
						c.description(t.GetDescription(), t.GetDescriptionZh()))
				}
				_ = w.Flush()
				c.problems(resp.GetProblems())
				return nil
			})
		},
	})
	return cmd
}

func (c *cmdCtx) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use: "version", Short: "Show the versions of cago and lima", Args: args(cobra.NoArgs),
		RunE: func(*cobra.Command, []string) error {
			return c.call("", func(client cagov1.CagoServiceClient) error {
				v, err := client.GetVersion(c.ctx, &cagov1.GetVersionRequest{})
				if err != nil {
					return err
				}
				c.say("version", v.GetCago(), v.GetLima())
				return nil
			})
		},
	}
}

// simple builds a command taking one NAME argument.
func (c *cmdCtx) simple(use, short string, f func(cagov1.CagoServiceClient, string) error) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Args: args(cobra.ExactArgs(1)),
		RunE: func(_ *cobra.Command, a []string) error {
			return c.call(a[0], func(client cagov1.CagoServiceClient) error { return f(client, a[0]) })
		},
	}
}

// table starts a table on stdout under the header at headerKey, its column
// titles separated by tabs.
func (c *cmdCtx) table(headerKey string) *table.Table {
	t := table.New(c.env.Stdout)
	t.Row(strings.Split(c.p.T(headerKey), "\t")...)
	return t
}

// description picks a Tool's or Template's description in the CLI's
// language: the Chinese one, when there is one, for Chinese.
func (c *cmdCtx) description(english, chinese string) string {
	if c.p.Lang() == i18n.Chinese && chinese != "" {
		return chinese
	}
	return english
}

func (c *cmdCtx) problems(problems []*cagov1.LoadProblem) {
	for _, p := range problems {
		c.printf(c.env.Stderr, "%s: %s\n", p.GetName(), p.GetMessage())
	}
}

func (c *cmdCtx) status(s cagov1.MachineStatus) string {
	switch s {
	case cagov1.MachineStatus_MACHINE_STATUS_NOT_CREATED:
		return c.p.T("status.not-created")
	case cagov1.MachineStatus_MACHINE_STATUS_STOPPED:
		return c.p.T("status.stopped")
	case cagov1.MachineStatus_MACHINE_STATUS_RUNNING:
		return c.p.T("status.running")
	case cagov1.MachineStatus_MACHINE_STATUS_BROKEN:
		return c.p.T("status.broken")
	case cagov1.MachineStatus_MACHINE_STATUS_STARTING:
		return c.p.T("state.starting")
	case cagov1.MachineStatus_MACHINE_STATUS_STOPPING:
		return c.p.T("state.stopping")
	default:
		return c.p.T("status.unknown")
	}
}

func (c *cmdCtx) source(builtIn bool) string {
	if builtIn {
		return c.p.T("source.built-in")
	}
	return c.p.T("source.user")
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
