// Package logging replaces CLASP's logging package (internal/logging): the translator only calls its two
// debug functions, off by default in CLASP, so Athanor keeps them silent instead of writing CLASP's log files.
package logging

// LogDebugMessage is silent in Athanor.
func LogDebugMessage(format string, args ...interface{}) {}

// LogDebugSSE is silent in Athanor.
func LogDebugSSE(direction, eventType, data string) {}
