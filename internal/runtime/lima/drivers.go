// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package lima

// Lima resolves vmType through its driver registry, both when creating an
// instance (in cagod) and when running it (in cago-supervisor). macOS's vz
// driver joins with the macOS port.
import _ "github.com/lima-vm/lima/v2/pkg/driver/qemu" // registers the qemu driver with Lima

// registeredVMTypes are the VM types whose driver is imported above:
// SelectBackend refuses the others.
var registeredVMTypes = []string{"qemu"}
