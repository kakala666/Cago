// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"maps"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	cagov1 "github.com/kakala666/cago/api/gen/cago/v1"
	"github.com/kakala666/cago/internal/app"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/domain"
)

// errorDomain is the ErrorInfo domain of every Cago error.
const errorDomain = "cago.v1"

// errYAMLExclusive refuses a create request that gives a field besides the
// whole configuration as YAML, which names the Machine or Identity itself.
var errYAMLExclusive = errors.New("must be empty when the whole configuration is given as YAML")

// classified is how an error is reported over the API.
type classified struct {
	code     codes.Code
	reason   string
	metadata map[string]string
}

// toStatus converts an error from the app into a gRPC status carrying an
// ErrorInfo with a stable reason code. The message is the error text, which
// never contains Secret values or proxy passwords.
func toStatus(err error) error {
	if err == nil {
		return nil
	}
	c := describe(err)
	st := status.New(c.code, err.Error())
	if withDetails, derr := st.WithDetails(&errdetails.ErrorInfo{
		Reason: c.reason, Domain: errorDomain, Metadata: c.metadata,
	}); derr == nil {
		st = withDetails
	}
	return st.Err()
}

// toProblem describes err, which did not fail the request it comes with,
// as toStatus would: its reason code, metadata and message.
func toProblem(err error) *cagov1.Problem {
	c := describe(err)
	return &cagov1.Problem{Reason: c.reason, Metadata: c.metadata, Message: err.Error()}
}

// describe is how err is reported: its code, reason code and metadata,
// the path of the field it is about included.
func describe(err error) classified {
	c := classify(err)
	if field := config.FieldOf(err); field != "" {
		if c.metadata == nil {
			c.metadata = map[string]string{}
		}
		c.metadata["field"] = field
	}
	return c
}

// checkMetadata is a Host Check's details, with its name and reason, so that
// clients describe it as `cago doctor` does.
func checkMetadata(check domain.HostCheck) map[string]string {
	metadata := map[string]string{}
	maps.Copy(metadata, check.Details)
	metadata["check"] = check.Name
	metadata["check-reason"] = string(check.Reason)
	return metadata
}

//nolint:gocyclo // a flat table of error types is the clearest form
func classify(err error) classified {
	var (
		unknownIdentity *domain.UnknownIdentityError
		notFound        *domain.NotFoundError
		stateErr        *app.MachineStateError
		missingSecret   *app.MissingSecretError
		identityInUse   *app.IdentityInUseError
		machinesRunning *app.MachinesRunningError
		lowMemory       *app.InsufficientMemoryError
		hostCheck       *app.HostCheckError
		secretStore     *app.SecretStoreError
		noProxyUser     *app.NoProxyUserError
		notRunning      *app.NotRunningError
		readOnlyMount   *app.ReadOnlyMountError
		offlineTools    *app.OfflineToolsError
		storageChange   *app.StorageChangeError
		storageMove     *domain.StorageMoveError
		configChanged   *app.ConfigChangedError
		unreachable     *app.MachineUnreachableError
		hostKey         *app.HostKeyMismatchError
		sessionLost     *app.SessionLostError
		noteLost        *app.SnapshotNoteError
		nameShared      *domain.SnapshotNameSharedError
	)
	switch {
	case errors.As(err, &noteLost):
		// First: what it wraps is the store's error, not the request's.
		return classified{code: codes.Internal, reason: "snapshot-note", metadata: map[string]string{
			"machine": noteLost.Machine, "snapshot": noteLost.Snapshot,
		}}
	case errors.Is(err, errYAMLExclusive):
		return invalid("yaml-exclusive", nil)
	case errors.As(err, &unknownIdentity):
		// not-found, as before: older clients know it by its field.
		return classified{code: codes.NotFound, reason: "not-found", metadata: map[string]string{
			"identity": unknownIdentity.Identity.String(),
		}}
	case errors.As(err, &notFound):
		return classified{code: codes.NotFound, reason: "not-found", metadata: map[string]string{
			"kind": string(notFound.Kind), "name": notFound.Name,
		}}
	case errors.Is(err, domain.ErrNotFound):
		return classified{code: codes.NotFound, reason: "not-found"}
	case errors.Is(err, domain.ErrExists):
		return classified{code: codes.AlreadyExists, reason: "already-exists"}
	case errors.As(err, &configChanged):
		return classified{code: codes.Aborted, reason: "config-changed", metadata: map[string]string{
			"kind": string(configChanged.Kind), "name": configChanged.Name,
		}}
	case errors.As(err, &nameShared):
		return classified{code: codes.FailedPrecondition, reason: "snapshot-name-shared", metadata: map[string]string{
			"machine": nameShared.Machine.String(), "snapshot": nameShared.Snapshot.String(),
			"count": strconv.Itoa(len(nameShared.IDs)), "ids": strings.Join(nameShared.IDs, ", "),
		}}
	case errors.As(err, &stateErr):
		return classified{
			code: codes.FailedPrecondition, reason: "machine-state",
			metadata: map[string]string{"machine": stateErr.Machine, "status": string(stateErr.Status)},
		}
	case errors.As(err, &missingSecret):
		return classified{code: codes.FailedPrecondition, reason: "missing-secret", metadata: map[string]string{
			"name": missingSecret.Name, "origin": string(missingSecret.Origin), "owner": missingSecret.Owner,
		}}
	case errors.As(err, &lowMemory):
		return classified{code: codes.ResourceExhausted, reason: "insufficient-memory", metadata: map[string]string{
			"machine": lowMemory.Machine, "needed": lowMemory.Needed.String(), "available": lowMemory.Available.String(),
		}}
	case errors.As(err, &hostCheck):
		return classified{code: codes.FailedPrecondition, reason: "host-check", metadata: checkMetadata(hostCheck.Check)}
	case errors.As(err, &secretStore):
		return classified{code: codes.FailedPrecondition, reason: "secret-store", metadata: checkMetadata(secretStore.Check)}
	case errors.As(err, &readOnlyMount):
		return classified{code: codes.FailedPrecondition, reason: "read-only-mount", metadata: map[string]string{
			"machine": readOnlyMount.Machine, "target": readOnlyMount.Target,
		}}
	case errors.As(err, &hostKey):
		return classified{code: codes.FailedPrecondition, reason: "host-key-mismatch", metadata: map[string]string{
			"machine": hostKey.Machine, "presented": hostKey.Got, "pinned": hostKey.Pinned,
		}}
	case errors.As(err, &unreachable):
		return classified{code: codes.FailedPrecondition, reason: "machine-unreachable", metadata: map[string]string{
			"machine": unreachable.Machine, "error": unreachable.Err.Error(),
		}}
	case errors.As(err, &sessionLost):
		return classified{code: codes.Aborted, reason: "session-lost", metadata: map[string]string{"machine": sessionLost.Machine}}
	case errors.As(err, &notRunning):
		return classified{code: codes.FailedPrecondition, reason: "not-running", metadata: map[string]string{"machine": notRunning.Machine}}
	case errors.As(err, &offlineTools):
		return classified{code: codes.FailedPrecondition, reason: "offline-tools", metadata: map[string]string{
			"machine": offlineTools.Machine, "tools": strings.Join(offlineTools.Tools, ", "),
		}}
	case errors.As(err, &noProxyUser):
		return classified{code: codes.FailedPrecondition, reason: "no-proxy-user", metadata: map[string]string{"machine": noProxyUser.Machine}}
	case errors.As(err, &machinesRunning):
		return classified{code: codes.FailedPrecondition, reason: "machines-running", metadata: map[string]string{
			"machines": strings.Join(machinesRunning.Machines, ", "),
		}}
	case errors.As(err, &identityInUse):
		return classified{code: codes.FailedPrecondition, reason: "identity-in-use", metadata: map[string]string{
			"identity": identityInUse.Identity, "machines": strings.Join(identityInUse.Machines, ","),
		}}
	case errors.As(err, &storageMove):
		metadata := map[string]string{"storage": storageMove.Storage.String(), "target": storageMove.Target.String()}
		switch storageMove.Reason {
		case domain.StorageMoveOccupied:
			metadata["occupied"] = storageMove.Occupied.String()
		case domain.StorageMoveNoSpace:
			metadata["needed"] = domain.ByteText(storageMove.Needed)
			metadata["free"] = domain.ByteText(storageMove.Free)
		}
		return invalid(string(storageMove.Reason), metadata)
	case errors.As(err, &storageChange):
		return invalid("storage-change", map[string]string{
			"field": "storage", "storage": storageChange.Storage.String(), "asked": storageChange.Asked.String(),
		})
	}
	// An invalid configuration or value, as the configuration format and
	// the domain report it.
	if reason, metadata := config.Reason(err); reason != "" {
		return invalid(reason, metadata)
	}
	return classified{code: codes.Internal, reason: "internal"}
}

func invalid(reason string, metadata map[string]string) classified {
	return classified{code: codes.InvalidArgument, reason: reason, metadata: metadata}
}
