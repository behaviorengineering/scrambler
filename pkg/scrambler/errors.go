package scrambler

import (
	"errors"

	"github.com/behaviorengineering/scrambler/internal/config"
	"github.com/behaviorengineering/scrambler/internal/keys"
	"github.com/behaviorengineering/scrambler/internal/mirror"
)

// Code names a kind of failure, so callers can act on it without reading the message.
type Code string

// The failures this package reports.
const (
	// CodeNotInitialised means the project has no .scrambler.json yet.
	CodeNotInitialised Code = "not_initialised"
	// CodeNoKey means no private key was found in the lookup order.
	CodeNoKey Code = "no_key"
	// CodeWrongKey means the private key found matches no public key in the config.
	CodeWrongKey Code = "wrong_key"
	// CodeUnsafeFile means a symlink or special file was found where only regular files are mirrored.
	CodeUnsafeFile Code = "unsafe_file"
	// CodeTooLarge means a file is over the size limit.
	CodeTooLarge Code = "too_large"
	// CodeInvalid means the caller passed something unusable, such as a nil context.
	CodeInvalid Code = "invalid"
	// CodeFailed is any other failure, such as a read or write error.
	CodeFailed Code = "failed"
)

// Error is the error type every function in this package returns. Match it with errors.As.
type Error struct {
	Code Code
	// Op is the function that failed, for example "Sync".
	Op  string
	Msg string
	Err error
}

func (e *Error) Error() string { return e.Msg }

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error { return e.Err }

func invalid(op, msg string) *Error {
	return &Error{Code: CodeInvalid, Op: op, Msg: msg}
}

// wrap turns an error from an internal package into an *Error with the right code.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}

	var already *Error
	if errors.As(err, &already) {
		return err
	}

	code := CodeFailed

	switch {
	case errors.Is(err, config.ErrNotInitialised):
		code = CodeNotInitialised
	case errors.Is(err, keys.ErrNoKey):
		code = CodeNoKey
	case errors.Is(err, keys.ErrMismatch):
		code = CodeWrongKey
	case errors.Is(err, mirror.ErrUnsafeFile):
		code = CodeUnsafeFile
	case errors.Is(err, mirror.ErrTooLarge):
		code = CodeTooLarge
	}

	return &Error{Code: code, Op: op, Msg: err.Error(), Err: err}
}
