// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package platform

// PipeSecurityDescriptor is the SDDL for cagod's named pipe: a protected DACL
// granting access to the owning user only. Remote clients are rejected
// separately by the pipe flags.
func PipeSecurityDescriptor(userSID string) string {
	return "D:P(A;;GA;;;" + userSID + ")"
}
