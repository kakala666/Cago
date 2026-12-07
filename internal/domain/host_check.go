// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package domain

// HostCheckStatus is how one Host Check came out.
type HostCheckStatus string

// Host Check outcomes: a failure keeps Machines from running; a warning does
// not, but something may not work as well as it could.
const (
	HostCheckPassed  HostCheckStatus = "pass"
	HostCheckWarning HostCheckStatus = "warn"
	HostCheckFailed  HostCheckStatus = "fail"
)

// HostCheck is the result of checking one thing the host needs to run
// Machines (`cago doctor`). Clients build localized text from Reason and
// Details, as they do for API errors.
type HostCheck struct {
	Name   string // what was checked, e.g. "qemu"
	Status HostCheckStatus
	Reason HostCheckReason
	// Details are the values the message needs, e.g. "version": "6.2.0".
	Details map[string]string
	// Fix lists commands that fix a warning or failure, for the user to
	// pick the one that matches their system.
	Fix []HostFix
}

// HostCheckReason is a stable code for a Host Check's outcome,
// "<check>/<outcome>", e.g. "qemu/too-old". Clients describe the ones they
// know and show a newer one as is.
type HostCheckReason string

// Host Check outcomes. The details each takes are listed beside it.
const (
	// Windows Hypervisor Platform (Windows).
	WHPXOK           HostCheckReason = "whpx/ok"
	WHPXNotEnabled   HostCheckReason = "whpx/not-enabled"
	WHPXNoHypervisor HostCheckReason = "whpx/no-hypervisor"
	WHPXUnknown      HostCheckReason = "whpx/unknown" // error

	// The QEMU that comes with Cago (Windows).
	CagosQEMUOK         HostCheckReason = "cagos-qemu/ok"         // dir
	CagosQEMUMissing    HostCheckReason = "cagos-qemu/missing"    // dir
	CagosQEMUIncomplete HostCheckReason = "cagos-qemu/incomplete" // dir, missing

	// The host's QEMU (Linux).
	QEMUOK             HostCheckReason = "qemu/ok"              // binary, version
	QEMUMissing        HostCheckReason = "qemu/missing"         // binary
	QEMUTooOld         HostCheckReason = "qemu/too-old"         // binary, version, minimum
	QEMUUnknownVersion HostCheckReason = "qemu/unknown-version" // binary, minimum

	// KVM (Linux).
	KVMOK       HostCheckReason = "kvm/ok"
	KVMNoAccess HostCheckReason = "kvm/no-access"
	KVMMissing  HostCheckReason = "kvm/missing"
	KVMError    HostCheckReason = "kvm/error" // error

	// Cago's virtiofsd (Linux).
	VirtiofsdOK       HostCheckReason = "virtiofsd/ok"
	VirtiofsdAppArmor HostCheckReason = "virtiofsd/apparmor" // error
	VirtiofsdSandbox  HostCheckReason = "virtiofsd/sandbox"  // error
	VirtiofsdMissing  HostCheckReason = "virtiofsd/missing"  // error

	// The Secret Service (Linux).
	SecretServiceOK           HostCheckReason = "secret-service/ok"
	SecretServiceNoSessionBus HostCheckReason = "secret-service/no-session-bus" // error
	SecretServiceMissing      HostCheckReason = "secret-service/missing"

	// Pings from Machines, sent without privileges (Linux).
	PingOK           HostCheckReason = "ping/ok"
	PingNotPermitted HostCheckReason = "ping/not-permitted" // range
	PingUnknown      HostCheckReason = "ping/unknown"       // error
)

// HostCheckReasons lists every Host Check reason, for clients to describe
// each.
func HostCheckReasons() []HostCheckReason {
	return []HostCheckReason{
		WHPXOK, WHPXNotEnabled, WHPXNoHypervisor, WHPXUnknown,
		CagosQEMUOK, CagosQEMUMissing, CagosQEMUIncomplete,
		QEMUOK, QEMUMissing, QEMUTooOld, QEMUUnknownVersion,
		KVMOK, KVMNoAccess, KVMMissing, KVMError,
		VirtiofsdOK, VirtiofsdAppArmor, VirtiofsdSandbox, VirtiofsdMissing,
		SecretServiceOK, SecretServiceNoSessionBus, SecretServiceMissing,
		PingOK, PingNotPermitted, PingUnknown,
	}
}

// HostFix is a command that fixes a Host Check, and where it applies
// (e.g. "Debian, Ubuntu"). Neither is translated.
type HostFix struct {
	Label   string
	Command string
}
