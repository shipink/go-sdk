package shipink

import (
	"context"
	"fmt"
	"time"
)

// Error codes the API documents in meta.code.
const (
	CodeInvalidInput = "INVALID_INPUT"
	CodeNotFound     = "NOT_FOUND"
	// CodeCredentialsInvalid: one of your own carrier accounts has wrong
	// credentials; the message names the carrier.
	CodeCredentialsInvalid = "CREDENTIALS_INVALID"
	// CodeCarrierUnavailable: the carrier is unreachable. No shipment was
	// created and any charge was reverted.
	CodeCarrierUnavailable = "CARRIER_UNAVAILABLE"
	// CodeCarrierRequestTimeout: the carrier did not answer in time. No
	// shipment was created and any charge was reverted.
	CodeCarrierRequestTimeout = "SHIPMENT_CARRIER_REQUEST_TIMEOUT"
)

// ErrorDetail is one entry of meta.details.
type ErrorDetail struct {
	// Field is the field that failed, or "carrier_error" for a message that
	// comes from the carrier.
	Field string `json:"field"`
	Error string `json:"error"`
}

// Error is an error answer from the API. Get it with errors.As:
//
//	var apiErr *shipink.Error
//	if errors.As(err, &apiErr) && apiErr.Code == shipink.CodeInvalidInput { ... }
type Error struct {
	StatusCode int // HTTP status
	// Code is stable and machine-readable (Code* constants). Branch on it,
	// not on Message, which is localized. Empty when the answer carried none.
	Code    string
	Message string
	Details []ErrorDetail
	Body    string // start of the raw answer, for diagnostics
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("shipink: %s (HTTP %d, %s)", e.Message, e.StatusCode, e.Code)
	}
	return fmt.Sprintf("shipink: %s (HTTP %d)", e.Message, e.StatusCode)
}

// Retryable is true when the API says nothing happened and the same request
// can be sent again.
func (e *Error) Retryable() bool {
	return e.Code == CodeCarrierUnavailable || e.Code == CodeCarrierRequestTimeout
}

// CarrierError returns the carrier's own message when the error came from the
// carrier. It is worth showing to the user.
func (e *Error) CarrierError() string {
	for _, d := range e.Details {
		if d.Field == "carrier_error" {
			return d.Error
		}
	}
	return ""
}

// AuthError means signing in failed: wrong username or password, or the
// account cannot sign in. It unwraps to the *Error with the details.
type AuthError struct {
	Err *Error
}

func (e *AuthError) Error() string { return "shipink: login failed: " + e.Err.Message }
func (e *AuthError) Unwrap() error { return e.Err }

// TimeoutError means the SDK's own time limit ran out (not your context's).
// The request is never repeated automatically, because it may have been
// processed: check before sending it again. errors.Is(err,
// context.DeadlineExceeded) is true for it.
type TimeoutError struct {
	Method  string
	Path    string
	Timeout time.Duration
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("shipink: no answer to %s %s within %s; the request may still have been processed, check before sending it again",
		e.Method, e.Path, e.Timeout)
}

func (e *TimeoutError) Unwrap() error { return context.DeadlineExceeded }
