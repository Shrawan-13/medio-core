package ytmusic

import (
	"errors"
	"fmt"
)

// Kind discriminates the failures this package returns. Every error returned
// by the public API is a *Error (or wraps one), so callers can branch with
// errors.As / the Is* helpers instead of string matching.
type Kind int

const (
	// KindTransport is a network-level failure (dial, TLS, timeout, cancel).
	KindTransport Kind = iota
	// KindIO is a response-body read failure.
	KindIO
	// KindJSON is a malformed-JSON failure.
	KindJSON
	// KindMissingField means a required field was absent from a payload.
	KindMissingField
	// KindMissing means a required structural element was absent.
	KindMissing
	// KindAPI is an error reported by the YouTube API (HTTP >= 400 body).
	KindAPI
	// KindHTTP is an HTTP failure with no parseable API message.
	KindHTTP
	// KindAuth means authentication was required, rejected, or expired.
	KindAuth
	// KindInvalidArg means a caller supplied an unusable argument.
	KindInvalidArg
)

func (k Kind) String() string {
	switch k {
	case KindTransport:
		return "transport"
	case KindIO:
		return "io"
	case KindJSON:
		return "json"
	case KindMissingField:
		return "missing field"
	case KindMissing:
		return "missing"
	case KindAPI:
		return "api"
	case KindHTTP:
		return "http"
	case KindAuth:
		return "auth"
	case KindInvalidArg:
		return "invalid argument"
	default:
		return "unknown"
	}
}

// Error is the single error type returned by this package.
type Error struct {
	Kind Kind

	// Field is the field/element name for KindMissingField / KindMissing.
	Field string
	// Msg is the detail for KindAPI / KindHTTP / KindAuth / KindInvalidArg.
	Msg string
	// Status is the HTTP status for KindHTTP / KindAPI / KindAuth (0 if n/a).
	Status int
	// Err is the wrapped cause for KindTransport / KindIO / KindJSON.
	Err error
}

func (e *Error) Error() string {
	switch e.Kind {
	case KindTransport:
		return "transport error: " + errText(e.Err)
	case KindIO:
		return "io error: " + errText(e.Err)
	case KindJSON:
		return "json error: " + errText(e.Err)
	case KindMissingField:
		return "missing field `" + e.Field + "`"
	case KindMissing:
		return "missing `" + e.Field + "`"
	case KindAPI:
		if e.Status != 0 {
			return fmt.Sprintf("youtube api error (http %d): %s", e.Status, e.Msg)
		}
		return "youtube api error: " + e.Msg
	case KindHTTP:
		return fmt.Sprintf("http error %d: %s", e.Status, e.Msg)
	case KindAuth:
		return "auth error: " + e.Msg
	case KindInvalidArg:
		return "invalid argument: " + e.Msg
	default:
		return fmt.Sprintf("unknown error kind %d", int(e.Kind))
	}
}

// Unwrap exposes the wrapped cause for errors.Is/errors.As.
func (e *Error) Unwrap() error { return e.Err }

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// Transport wraps a network failure.
func Transport(err error) *Error { return &Error{Kind: KindTransport, Err: err} }

// IO wraps a body-read failure.
func IO(err error) *Error { return &Error{Kind: KindIO, Err: err} }

// JSON wraps a malformed-JSON failure.
func JSON(err error) *Error { return &Error{Kind: KindJSON, Err: err} }

// MissingField reports a required field that was absent.
func MissingField(field string) *Error { return &Error{Kind: KindMissingField, Field: field} }

// Missing reports a required structural element that was absent.
func Missing(field string) *Error { return &Error{Kind: KindMissing, Field: field} }

// API reports an error surfaced by the YouTube API.
func API(status int, msg string) *Error { return &Error{Kind: KindAPI, Status: status, Msg: msg} }

// HTTPError reports an HTTP failure without an API message.
func HTTPError(status int, msg string) *Error {
	return &Error{Kind: KindHTTP, Status: status, Msg: msg}
}

// AuthError reports an authentication failure.
func AuthError(msg string) *Error { return &Error{Kind: KindAuth, Msg: msg} }

// InvalidArg reports an unusable caller argument.
func InvalidArg(msg string) *Error { return &Error{Kind: KindInvalidArg, Msg: msg} }

func kindIs(err error, k Kind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == k
}

// IsMissingField reports whether err is a KindMissingField error.
func IsMissingField(err error) bool { return kindIs(err, KindMissingField) }

// IsMissing reports whether err is a KindMissing error.
func IsMissing(err error) bool { return kindIs(err, KindMissing) }

// IsAPI reports whether err is a KindAPI error.
func IsAPI(err error) bool { return kindIs(err, KindAPI) }

// IsTransport reports whether err is a KindTransport error.
func IsTransport(err error) bool { return kindIs(err, KindTransport) }

// IsAuth reports whether err is a KindAuth error (missing/rejected login).
func IsAuth(err error) bool { return kindIs(err, KindAuth) }
