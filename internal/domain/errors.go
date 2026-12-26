package domain

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound indicates a requested domain entity does not exist or is not accessible within the tenant scope.
	ErrNotFound = errors.New("resource not found")
	// ErrValidation indicates an input or state transition violates domain validation rules.
	ErrValidation = errors.New("validation failed")
	// ErrConflict indicates a state or resource conflict (e.g., insufficient stock or duplicate constraint).
	ErrConflict = errors.New("resource conflict")
	// ErrUnauthorized indicates missing or invalid authentication credentials.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden indicates the caller lacks permission to perform the requested operation.
	ErrForbidden = errors.New("forbidden")
)

// Error wraps a base sentinel error category (such as ErrNotFound or ErrValidation)
// while preserving a clean, human-readable message on Error().
type Error struct {
	Kind    error
	Message string
}

// Error returns the specific domain message, falling back to the underlying Kind error string.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	return ""
}

// Unwrap exposes the underlying error category for errors.Is and errors.As checks.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Kind
}

// Wrap creates a typed domain Error chained under parent (which itself may wrap a base sentinel category).
func Wrap(parent error, message string) error {
	return &Error{
		Kind:    parent,
		Message: message,
	}
}

// Wrapf creates a formatted typed domain Error chained under parent.
func Wrapf(parent error, format string, args ...any) error {
	return &Error{
		Kind:    parent,
		Message: fmt.Sprintf(format, args...),
	}
}

// NewNotFound constructs a domain error categorized under ErrNotFound.
func NewNotFound(message string) error {
	return Wrap(ErrNotFound, message)
}

// NewNotFoundf constructs a formatted domain error categorized under ErrNotFound.
func NewNotFoundf(format string, args ...any) error {
	return Wrapf(ErrNotFound, format, args...)
}

// NewValidation constructs a domain error categorized under ErrValidation.
func NewValidation(message string) error {
	return Wrap(ErrValidation, message)
}

// NewValidationf constructs a formatted domain error categorized under ErrValidation.
func NewValidationf(format string, args ...any) error {
	return Wrapf(ErrValidation, format, args...)
}

// NewConflict constructs a domain error categorized under ErrConflict.
func NewConflict(message string) error {
	return Wrap(ErrConflict, message)
}

// NewUnauthorized constructs a domain error categorized under ErrUnauthorized.
func NewUnauthorized(message string) error {
	return Wrap(ErrUnauthorized, message)
}

// NewForbidden constructs a domain error categorized under ErrForbidden.
func NewForbidden(message string) error {
	return Wrap(ErrForbidden, message)
}
