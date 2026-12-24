//go:build !wasm

package output

import (
	"time"
)

// NewSpinnerWithOutput returns the terminal spinner for native builds.
func NewSpinnerWithOutput(noColor bool, outputFormat string) Spinner {
	return &terminalSpinner{
		stop:         make(chan bool, 1),
		frameRate:    150 * time.Millisecond, // Slightly slower for better visibility
		noColor:      noColor,
		outputFormat: outputFormat,
		style:        SpinnerStyleFancy,
	}
}
