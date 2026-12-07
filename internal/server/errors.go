// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"maps"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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
	c := classify(err)
	if field := config.FieldOf(err); field != "" {
		if c.metadata == nil {
			c.metadata = map[string]string{}
		}
		c.metadata["field"] = field
	}
	st := status.New(c.code, err.Error())
	if withDetails, derr := st.WithDetails(&errdetails.ErrorInfo{
		Reason: c.reason, Domain: errorDomain, Metadata: c.metadata,
	}); derr == nil {
		st = withDetails
	}
	return st.Err()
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

func invalid(reason string, metadata map[string]string) classified {
	return classified{code: codes.InvalidArgument, reason: reason, metadata: metadata}
}

//nolint:gocyclo // a flat table of error types is the clearest form
func classify(err error) classified {
	var (
		machineName     *domain.MachineNameError
		identityName    *domain.IdentityNameError
		snapshotName    *domain.SnapshotNameError
		toolName        *domain.ToolNameError
		templateName    *domain.TemplateNameError
		proxyErr        *domain.ProxyError
		egressErr       *domain.EgressError
		guestPath       *domain.GuestPathError
		hostPath        *domain.HostPathError
		mountConflict   *domain.MountConflictError
		envName         *domain.EnvNameError
		envConflict     *domain.EnvConflictError
		localeErr       *domain.LocaleError
		sizeErr         *domain.SizeError
		portErr         *domain.PortError
		forwardErr      *domain.PortForwardConflictError
		resourcesErr    *domain.ResourcesError
		syncMountErr    *domain.SyncMountError
		machineErr      *domain.MachineError
		toolUpdate      *domain.ToolUpdateError
		headerErr       *config.HeaderError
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
		unknownTool     *domain.UnknownToolError
		toolVersion     *domain.ToolVersionError
		toolDef         *domain.ToolDefinitionError
		imageMirror     *domain.ImageMirrorError
		storageChange   *app.StorageChangeError
		configChanged   *app.ConfigChangedError
	)
	switch {
	case errors.Is(err, errYAMLExclusive):
		return invalid("yaml-exclusive", nil)
	case errors.Is(err, domain.ErrNotFound):
		return classified{code: codes.NotFound, reason: "not-found"}
	case errors.Is(err, domain.ErrExists):
		return classified{code: codes.AlreadyExists, reason: "already-exists"}
	case errors.As(err, &configChanged):
		return classified{code: codes.Aborted, reason: "config-changed", metadata: map[string]string{
			"kind": string(configChanged.Kind), "name": configChanged.Name,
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
	case errors.As(err, &machineName):
		return invalid("machine-name/"+string(machineName.Reason), nil)
	case errors.As(err, &identityName):
		return invalid("identity-name/"+string(identityName.Reason), nil)
	case errors.As(err, &snapshotName):
		return invalid("snapshot-name/"+string(snapshotName.Reason), nil)
	case errors.As(err, &toolName):
		return invalid("tool-name", nil)
	case errors.As(err, &templateName):
		return invalid("template-name", nil)
	case errors.As(err, &proxyErr):
		return invalid("proxy/"+string(proxyErr.Reason), nil)
	case errors.As(err, &egressErr):
		return invalid("egress/"+string(egressErr.Reason), nil)
	case errors.As(err, &guestPath):
		return invalid("guest-path/"+string(guestPath.Reason), nil)
	case errors.As(err, &hostPath):
		return invalid("host-path/"+string(hostPath.Reason), nil)
	case errors.As(err, &mountConflict):
		return invalid("mount/"+string(mountConflict.Reason), map[string]string{
			"target": mountConflict.Target.String(), "other": mountConflict.Other.String(),
		})
	case errors.As(err, &envName):
		return invalid("env-name", map[string]string{"name": envName.Input})
	case errors.As(err, &envConflict):
		return invalid("env-conflict", map[string]string{"name": envConflict.Name})
	case errors.As(err, &localeErr):
		return invalid("locale/"+localeErr.What, nil)
	case errors.As(err, &sizeErr):
		return invalid("size", nil)
	case errors.As(err, &portErr):
		return invalid("port", nil)
	case errors.As(err, &forwardErr):
		return invalid("port-forward-conflict", nil)
	case errors.As(err, &resourcesErr):
		return invalid("resources", nil)
	case errors.As(err, &syncMountErr):
		return invalid("sync-mount", map[string]string{"target": syncMountErr.Target.String()})
	case errors.As(err, &machineErr):
		return invalid("machine", nil)
	case errors.As(err, &unknownTool):
		return invalid("unknown-tool", map[string]string{"tool": unknownTool.Name})
	case errors.As(err, &toolVersion):
		return invalid("tool-version", map[string]string{"tool": toolVersion.Tool, "version": toolVersion.Version})
	case errors.As(err, &toolDef):
		return invalid("tool-definition", map[string]string{"tool": toolDef.Tool})
	case errors.As(err, &toolUpdate):
		return invalid("tool-update", map[string]string{"tool": toolUpdate.Tool})
	case errors.As(err, &imageMirror):
		return invalid("image-mirror", map[string]string{"mirror": imageMirror.Input})
	case errors.As(err, &storageChange):
		return invalid("storage-change", map[string]string{
			"field": "storage", "storage": storageChange.Storage.String(), "asked": storageChange.Asked.String(),
		})
	case errors.As(err, &headerErr):
		return invalid("config-header", nil)
	case errors.Is(err, config.ErrSyntax):
		return invalid("config-syntax", nil)
	default:
		return classified{code: codes.Internal, reason: "internal"}
	}
}
