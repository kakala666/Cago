// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/config"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// ServiceError is how a service method fails, as the frontend receives it: Wails
// passes it, marshalled to JSON, as the cause of the rejected promise.
type ServiceError struct {
	// Code is the reason code: cagod's for API errors, or one of the
	// codes below.
	Code string `json:"code"`
	// Message is localized, ready to show.
	Message string `json:"message"`
	// Field is the path of the form field the error is about, if any.
	Field string `json:"field,omitempty"`
	// Line is the line, from 1, of the YAML text the error is about, if it
	// is about one: where Field is written, or where the syntax breaks.
	Line int `json:"line,omitempty"`
}

func (e *ServiceError) Error() string { return e.Message }

// Reason codes of errors that do not come from cagod's API.
const (
	// CodeCagodStart: cagod was not running and could not be started.
	CodeCagodStart = "cagod-start"
	// CodeCagodUnavailable: cagod does not answer.
	CodeCagodUnavailable = "cagod-unavailable"
	// CodeCagodTooOld: cagod does not know the call, being from an older
	// Cago; the message says how to restart it.
	CodeCagodTooOld = "cagod-too-old"
	// CodeCanceled: the call was canceled, as the frontend does when it no
	// longer needs the answer.
	CodeCanceled = "canceled"
	// CodeInternal: anything else.
	CodeInternal = "internal"
	// CodeInvalidConfig: a configuration the UI checked before sending it,
	// invalid in a way that has no reason code of cagod's (one that has
	// gets cagod's code); Field says where, if known.
	CodeInvalidConfig = "invalid-config"
	// CodeConfigSyntax: a configuration that is not valid YAML, or has an
	// unknown field; cagod's code for it too.
	CodeConfigSyntax = "config-syntax"
	// CodeRenamed: a Machine's configuration edited to name another.
	CodeRenamed = "machine-renamed"
	// CodeIdentityRenamed: an Identity's configuration edited to name
	// another.
	CodeIdentityRenamed = "identity-renamed"
	// CodeConfigChanged: a save refused because the configuration changed
	// since it was read, at the version saved with; cagod's code. The user
	// reloads it and makes the change again.
	CodeConfigChanged = "config-changed"
	// CodeSecretsLeft: a Machine deleted, but not its Secrets or proxy
	// password; the message says how to remove them by hand.
	CodeSecretsLeft = "secrets-left"
	// CodeNoteNotSaved: a Snapshot taken by a cagod older than notes, which
	// did not keep the note it was given.
	CodeNoteNotSaved = "note-not-saved"
	// CodeLanguageFromEnv: the language cannot be chosen in the UI, as
	// CAGO_LANG decides it.
	CodeLanguageFromEnv = "language-from-env"
)

// uiError turns err into a *ServiceError with a message in b's language.
func (b *Backend) uiError(err error) *ServiceError {
	return b.uiErrorAbout(err, "")
}

// uiErrorAbout is uiError for an error about subject, what the user named,
// such as a Machine.
func (b *Backend) uiErrorAbout(err error, subject string) *ServiceError {
	if e, ok := errors.AsType[*ServiceError](err); ok {
		return e
	}
	if _, ok := errors.AsType[*client.StartError](err); ok {
		return &ServiceError{Code: CodeCagodStart, Message: reason.Describe(b.printer(), err, subject)}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &ServiceError{Code: CodeCanceled, Message: b.printer().T("error.generic", err.Error())}
	}
	st, ok := status.FromError(err)
	if !ok {
		return &ServiceError{Code: CodeInternal, Message: b.printer().T("error.generic", err.Error())}
	}
	switch st.Code() {
	case codes.Unavailable:
		return &ServiceError{Code: CodeCagodUnavailable, Message: b.printer().T("error.cagod-unavailable")}
	case codes.Canceled, codes.DeadlineExceeded:
		return &ServiceError{Code: CodeCanceled, Message: b.printer().T("error.generic", st.Message())}
	case codes.Unimplemented:
		// The call is newer than the cagod.
		pidFile := b.pidFile
		if pidFile == "" {
			pidFile = "cagod.pid"
		}
		return &ServiceError{Code: CodeCagodTooOld, Message: b.printer().T("error.cagod-too-old-ui", pidFile)}
	}
	code, field := reason.Code(err)
	if code == "" {
		code = CodeInternal
	}
	return &ServiceError{Code: code, Message: reason.Message(b.printer(), err, subject), Field: field}
}

// localError is the UI error of err, an invalid configuration or value the
// UI found itself before sending it, as cagod would report it: with cagod's
// reason code and field, or field if err names none. An error of a kind
// with no reason code is CodeInvalidConfig.
func (b *Backend) localError(err error, field string) *ServiceError {
	code, meta := config.Reason(err)
	if f := config.FieldOf(err); f != "" {
		field = f
	}
	msg := reason.Text(b.printer(), code, meta, err.Error(), "")
	if msg == "" {
		code, msg = CodeInvalidConfig, b.printer().T("error.invalid-config", err.Error())
	}
	return &ServiceError{Code: code, Message: msg, Field: field}
}
