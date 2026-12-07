// SPDX-FileCopyrightText: Copyright The Cago Authors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"context"
	"errors"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kakala666/cago/internal/client"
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
)

// uiError turns err into an *Error with a message in b's language.
func (b *Backend) uiError(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if se, ok := errors.AsType[*client.StartError](err); ok {
		var msg string
		switch se.Failure {
		case client.StartFailed:
			msg = b.p.T("error.cagod-start", se.Err, se.Log)
		case client.StartExited:
			msg = b.p.T("error.cagod-exited", se.Err, se.Log)
		default:
			msg = b.p.T("error.cagod-timeout", se.Timeout, se.Log)
		}
		return &Error{Code: CodeCagodStart, Message: msg}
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
	var info *errdetails.ErrorInfo
	for _, d := range st.Details() {
		if i, ok := d.(*errdetails.ErrorInfo); ok {
			info = i
		}
	}
	if info == nil {
		return &Error{Code: CodeInternal, Message: b.p.T("error.generic", st.Message())}
	}
	meta := info.GetMetadata()
	e := &Error{Code: info.GetReason(), Field: meta["field"]}
	switch e.Code {
	case "machines-running":
		e.Message = b.p.T("error.machines-running", meta["machines"])
	case "image-mirror":
		e.Message = b.p.T("error.image-mirror", meta["mirror"])
	case "storage-change":
		e.Message = b.p.T("error.storage-change", meta["storage"])
	default:
		e.Message = b.p.T("error.generic", st.Message())
	}
	return e
}
