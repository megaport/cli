//go:build js && wasm

package output

import (
	"fmt"
	"os"
	"sync"
	"syscall/js"

	"github.com/fatih/color"
)

// wasmSpinner is a WASM-specific spinner that uses JavaScript callbacks
// instead of trying to update in-place (which doesn't work in buffered WASM output)
type wasmSpinner struct {
	mu           sync.Mutex
	stopped      bool
	noColor      bool
	jsSpinnerID  js.Value
	outputFormat string
}

// NewSpinnerWithOutput returns the JavaScript spinner for WASM builds.
func NewSpinnerWithOutput(noColor bool, outputFormat string) Spinner {
	return &wasmSpinner{
		noColor:      noColor,
		outputFormat: outputFormat,
	}
}

// Start begins the spinner animation via JavaScript. It does nothing after Stop.
func (s *wasmSpinner) Start(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}

	if js.Global().Get("wasmStartSpinner").IsUndefined() {
		// Fallback: Do NOT print anything in WASM mode
		// The spinner is purely visual via JavaScript
		return
	}

	// Call JavaScript function to start spinner animation
	s.jsSpinnerID = js.Global().Call("wasmStartSpinner", prefix)

	// Also log to console for debugging
	js.Global().Get("console").Call("log", "🔄 WASM Spinner started (ID: "+s.jsSpinnerID.String()+"): "+prefix)
}

// StartWithElapsed starts the spinner without the elapsed time, because the
// JavaScript spinner takes its message only once.
func (s *wasmSpinner) StartWithElapsed(prefix string) {
	s.Start(prefix)
}

// Stop stops the spinner. Safe to call more than once and from multiple goroutines.
func (s *wasmSpinner) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.stopped = true

	if s.jsSpinnerID.IsUndefined() || s.jsSpinnerID.IsNull() {
		return
	}
	if !js.Global().Get("wasmStopSpinner").IsUndefined() {
		js.Global().Call("wasmStopSpinner", s.jsSpinnerID)
	}
}

// StopWithSuccess stops the spinner and shows a success message
func (s *wasmSpinner) StopWithSuccess(msg string) {
	s.Stop()
	if IsQuiet() {
		return
	}
	// The captured output buffer has no separate stdout/stderr split. For
	// machine-readable formats, a success line in the buffer could become the
	// entire captured response, so write it to stderr instead.
	if isMachineReadableFormat(s.outputFormat) {
		writeSpinnerSuccess(os.Stderr, msg, s.noColor)
		return
	}

	// msg is passed as an arg (not the format string) so a literal "%" in
	// caller-supplied text isn't interpreted as a missing verb.
	PrintSuccess("%s", s.noColor, msg)
}

// Override spinner functions to use WASM-specific implementation
func init() {
	// In WASM, spinners don't work well due to buffered output
	// We'll rely on JavaScript-side spinner implementation
	js.Global().Get("console").Call("log", "🔧 WASM spinner module initialized")
}

// PrintResourceListingWasm creates an enhanced spinner for WASM
func PrintResourceListingWasm(resourceType string, noColor bool, outputFormat string) Spinner {
	msg := "Listing " + resourceType + "s..."
	// Use WASM-enabled spinner
	spinner := NewSpinnerWithOutput(noColor, outputFormat)
	spinner.Start(msg)
	return spinner
}

// PrintResourceGettingWasm creates an enhanced spinner for WASM
func PrintResourceGettingWasm(resourceType, uid string, noColor bool, outputFormat string) Spinner {
	uidFormatted := FormatUID(uid, noColor)
	msg := "Getting " + resourceType + " " + uidFormatted + " details..."
	spinner := NewSpinnerWithOutput(noColor, outputFormat)
	spinner.Start(msg)
	return spinner
}

// PrintLoggingInWasm creates an enhanced spinner for WASM login
func PrintLoggingInWasm(noColor bool, outputFormat string) Spinner {
	msg := "Logging in to Megaport..."
	spinner := NewSpinnerWithOutput(noColor, outputFormat)
	spinner.Start(msg)
	return spinner
}

// WasmLoadingMessage shows a static loading indicator that works in buffered output
func WasmLoadingMessage(message string, noColor bool) {
	if noColor {
		fmt.Printf("⏳ %s\n", message)
	} else {
		// Create a prominent loading box
		border := color.New(color.FgHiCyan, color.Bold).Sprint("╔════════════════════════════════════════╗")
		bottom := color.New(color.FgHiCyan, color.Bold).Sprint("╚════════════════════════════════════════╝")
		icon := color.New(color.FgHiCyan, color.Bold).Sprint("⏳")
		text := color.New(color.FgHiWhite, color.Bold).Sprint(message)

		fmt.Println(border)
		fmt.Printf("║ %s  %-35s ║\n", icon, text)
		fmt.Println(bottom)
	}

	// Notify JavaScript
	if !js.Global().Get("wasmShowLoading").IsUndefined() {
		js.Global().Call("wasmShowLoading", message)
	}
}
