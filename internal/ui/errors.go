// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kakala666/cago/internal/client"
	"github.com/kakala666/cago/internal/i18n/reason"
)

// Error is how a service method fails, as the frontend receives it: Wails
// passes it, marshalled to JSON, as the cause of the rejected promise.
type Error struct {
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

func (e *Error) Error() string { return e.Message }

// Reason codes of errors that do not come from cagod's API.
const (
	// CodeCagodStart: cagod was not running and could not be started.
	CodeCagodStart = "cagod-start"
	// CodeCagodUnavailable: cagod does not answer.
	CodeCagodUnavailable = "cagod-unavailable"
	// CodeCanceled: the call was canceled, as the frontend does when it no
	// longer needs the answer.
	CodeCanceled = "canceled"
	// CodeInternal: anything else.
	CodeInternal = "internal"
	// CodeInvalidConfig: a configuration the UI checked before sending it,
	// as cagod would; Field says where, if known.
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
)

// uiError turns err into an *Error with a message in b's language.
func (b *Backend) uiError(err error) *Error {
	return b.uiErrorAbout(err, "")
}

// uiErrorAbout is uiError for an error about subject, what the user named,
// such as a Machine.
func (b *Backend) uiErrorAbout(err error, subject string) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if _, ok := errors.AsType[*client.StartError](err); ok {
		return &Error{Code: CodeCagodStart, Message: reason.Describe(b.p, err, subject)}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &Error{Code: CodeCanceled, Message: b.p.T("error.generic", err.Error())}
	}
	st, ok := status.FromError(err)
	if !ok {
		return &Error{Code: CodeInternal, Message: b.p.T("error.generic", err.Error())}
	}
	switch st.Code() {
	case codes.Unavailable:
		return &Error{Code: CodeCagodUnavailable, Message: b.p.T("error.cagod-unavailable")}
	case codes.Canceled, codes.DeadlineExceeded:
		return &Error{Code: CodeCanceled, Message: b.p.T("error.generic", st.Message())}
	}
	code, field := reason.Code(err)
	if code == "" {
		code = CodeInternal
	}
	return &Error{Code: code, Message: reason.Describe(b.p, err, subject), Field: field}
}
