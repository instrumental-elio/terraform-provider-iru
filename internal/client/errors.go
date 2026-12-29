package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// APIError is a non-2xx response. Body is retained for diagnostics; callers should
// avoid surfacing it verbatim if it may contain sensitive data.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string { return e.message(nil) }

func (e *APIError) message(hidden func(pointer string) bool) string {
	if message := problemMessage(e.Body, hidden); message != "" {
		return fmt.Sprintf("iru API error: status=%d: %s", e.StatusCode, message)
	}
	return fmt.Sprintf("iru API error: status=%d body=%s", e.StatusCode, e.Body)
}

// ErrorHidingDetails returns the text of err. A problem that Iru reports at a pointer
// for which hidden is true shows only that pointer.
func ErrorHidingDetails(err error, hidden func(pointer string) bool) string {
	var response interface {
		error
		message(hidden func(pointer string) bool) string
	}
	if !errors.As(err, &response) {
		return err.Error()
	}
	return strings.Replace(err.Error(), response.Error(), response.message(hidden), 1)
}

// problemMessage summarises an application/problem+json body as used by API v2.
// It returns "" when body is not in that format. hidden is that of ErrorHidingDetails,
// or nil to hide nothing.
func problemMessage(body string, hidden func(pointer string) bool) string {
	var problem struct {
		Errors []struct {
			Title   string `json:"title"`
			Detail  string `json:"detail"`
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &problem); err != nil {
		return ""
	}
	var messages []string
	for _, entry := range problem.Errors {
		message := entry.Detail
		if message == "" {
			message = entry.Title
		}
		if hidden != nil && hidden(entry.Pointer) {
			message = "details hidden"
		}
		if message == "" {
			continue
		}
		if entry.Pointer != "" {
			message += " (" + entry.Pointer + ")"
		}
		messages = append(messages, message)
	}
	return strings.Join(messages, "; ")
}

// NotFoundError is a sentinel for 404 responses so Read can drop the resource from
// state instead of hard-failing the plan.
type NotFoundError struct {
	Body string
}

func (e *NotFoundError) Error() string { return e.message(nil) }

func (e *NotFoundError) message(hidden func(pointer string) bool) string {
	if message := problemMessage(e.Body, hidden); message != "" {
		return "iru API error: not found: " + message
	}
	return "iru API error: not found"
}

// IsNotFound reports whether err is (or wraps) a NotFoundError.
func IsNotFound(err error) bool {
	var nfe *NotFoundError
	return errors.As(err, &nfe)
}

// TransportError is a request that got no complete response. Iru may have acted on it.
type TransportError struct {
	Err error
}

func (e *TransportError) Error() string { return e.Err.Error() }

func (e *TransportError) Unwrap() error { return e.Err }

// AffectsEveryRequest reports whether err says nothing about the requested object, so
// that other requests are likely to fail too: Iru did not answer or not as an API does,
// or it refused the token.
func AffectsEveryRequest(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests:
			return true
		}
		return apiErr.StatusCode >= http.StatusInternalServerError
	}
	var transportErr *TransportError
	if errors.As(err, &transportErr) {
		return true
	}
	for _, general := range []error{errDecode, errNoData, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, general) {
			return true
		}
	}
	return false
}
