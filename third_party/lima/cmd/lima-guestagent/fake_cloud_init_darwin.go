// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/lima-vm/lima/v2/pkg/guestagent/fakecloudinit"
	"github.com/spf13/cobra"
)

func newFakeCloudInitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fake-cloud-init",
		Short: "Run fake cloud-init",
		RunE:  fakeCloudInitAction,
	}
	return cmd
}

func fakeCloudInitAction(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	return fakecloudinit.Run(ctx)
}
