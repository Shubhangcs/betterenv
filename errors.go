package betterenv

import (
	"errors"
	"fmt"
)

// Sentinel errors. Use errors.Is to test for them.
var (
	// ErrRequiredMissing is the cause wrapped by *MissingError.
	ErrRequiredMissing = errors.New("betterenv: required variable missing")

	// ErrInvalidSyntax is the cause wrapped by *ParseError.
	ErrInvalidSyntax = errors.New("betterenv: invalid syntax")
)

// ParseError describes a syntax error encountered while reading an env file.
// It unwraps to ErrInvalidSyntax.
type ParseError struct {
	File string // file in which the error occurred ("<string>" for Parse)
	Line int    // 1-based line number
	Msg  string // human-readable description
}

func (e *ParseError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("betterenv: parse error in %s at line %d: %s", e.File, e.Line, e.Msg)
	}
	return fmt.Sprintf("betterenv: parse error at line %d: %s", e.Line, e.Msg)
}

func (e *ParseError) Unwrap() error { return ErrInvalidSyntax }

// MissingError reports one or more required variables that were not set after
// loading. It unwraps to ErrRequiredMissing.
type MissingError struct {
	Keys []string // names of the variables that are missing
}

func (e *MissingError) Error() string {
	return fmt.Sprintf("betterenv: required variables not set: %v", e.Keys)
}

func (e *MissingError) Unwrap() error { return ErrRequiredMissing }
