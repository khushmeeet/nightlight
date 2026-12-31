package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/khushmeeet/nightlight/server/internal/auth"
	"github.com/khushmeeet/nightlight/server/internal/store"
	"github.com/khushmeeet/nightlight/server/internal/table"
)

// Error is an error the client is meant to see. Any other error a handler
// returns is logged and reported as a plain 500.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Field names the request field at fault, for form errors.
	Field string `json:"field,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func newError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// invalid reports a bad value in a request field.
func invalid(field, message string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "invalid", Message: message, Field: field}
}

var (
	errBadJSON      = newError(http.StatusBadRequest, "bad_request", "The request body is not valid JSON.")
	errUnauthorized = newError(http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
	errNotFound     = newError(http.StatusNotFound, "not_found", "Not found.")
	errBadText      = newError(http.StatusBadRequest, "bad_request", "The request contains characters nothing can be called.")
	errTooSlow      = newError(http.StatusRequestTimeout, "too_slow", "The request took too long to arrive.")
	errBusy         = newError(http.StatusServiceUnavailable, "busy", "A lot of people are signing in right now. Try again in a minute.")
	errTooMany      = newError(http.StatusTooManyRequests, "rate_limited", "Too many attempts. Wait a few minutes and try again.")
)

// handlerFunc is an HTTP handler that reports failure by returning an
// error instead of writing it.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		return // they left before it was answered
	}
	var (
		e  *Error
		te *table.Error
	)
	if errors.As(err, &te) {
		e = &Error{Status: te.HTTPStatus(), Code: te.Code, Message: te.Message}
	} else if store.IsBadText(err) {
		e = errBadText
	} else if errors.Is(err, auth.ErrBusy) {
		e = errBusy
	} else if !errors.As(err, &e) {
		s.log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		e = newError(http.StatusInternalServerError, "internal", "Something went wrong on our side.")
	}
	switch e.Status {
	case http.StatusTooManyRequests:
		w.Header().Set("Retry-After", strconv.Itoa(5*60))
	case http.StatusServiceUnavailable:
		w.Header().Set("Retry-After", strconv.Itoa(60))
	}
	writeJSON(w, e.Status, map[string]*Error{"error": e})
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(v)
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// maxBodyBytes caps request bodies; no request needs more.
const maxBodyBytes = 64 << 10

// decode reads a JSON request body into v.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return newError(http.StatusBadRequest, "bad_request", "The request body is empty.")
		}
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return newError(http.StatusRequestEntityTooLarge, "too_large", "The request body is too large.")
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return errTooSlow
		}
		return errBadJSON
	}
	return nil
}
