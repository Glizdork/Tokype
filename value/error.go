package value

import (
	"Tokype/diagnostic"
	"fmt"
)

type RuntimeError struct {
	Message string
	File    string
	Line    int
	Column  int
}

func (e *RuntimeError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
	}
	return e.Message
}

func (e *RuntimeError) ToDiagnostic() diagnostic.Diagnostic {
	return diagnostic.Diagnostic{
		File:     e.File,
		Line:     e.Line,
		Column:   e.Column,
		Severity: diagnostic.Error,
		Message:  e.Message,
	}
}

func NewRuntimeError(msg string, line, col int) *RuntimeError {
	return &RuntimeError{Message: msg, Line: line, Column: col}
}
