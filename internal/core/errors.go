package core

import "errors"

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrInvalidInput = errors.New("invalid input")
	ErrNoWorkspace  = errors.New("no workspace found")
	ErrLocked       = errors.New("database locked")
)
