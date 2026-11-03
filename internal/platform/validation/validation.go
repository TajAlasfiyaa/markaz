// Package validation holds the error stores return for bad user input.
package validation

import (
	"sort"
	"strings"
)

// Error lists the fields that failed validation, each with a short reason
// such as "required". The API returns the map as is.
type Error struct {
	Fields map[string]string
}

func (e *Error) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for f, msg := range e.Fields {
		parts = append(parts, f+": "+msg)
	}
	sort.Strings(parts)
	return "invalid input: " + strings.Join(parts, ", ")
}

// Check returns an *Error when fields is not empty, nil otherwise.
func Check(fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return &Error{Fields: fields}
}
