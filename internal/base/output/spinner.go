package output

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/fatih/color"
)

// Spinner style constants.
const (
	SpinnerStyleDefault = "default"
	SpinnerStyleFancy   = "fancy"
)

// spinnerColors is a pre-allocated slice of color functions for spinner animation.
// Allocated once to avoid per-frame allocation in the spinner goroutine loop.
var spinnerColors = []func(...any) string{
	color.New(color.FgHiCyan, color.Bold).SprintFunc(),
	color.New(color.FgHiBlue, color.Bold).SprintFunc(),
	color.New(color.FgHiMagenta, color.Bold).SprintFunc(),
	color.New(color.FgHiGreen, color.Bold).SprintFunc(),
}

// Default spinner characters (Braille dots)
var spinnerChars = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Fancy spinner with colors
var spinnerCharsFancy = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}

// Spinner shows progress while a command waits for the API.
// terminalSpinner implements it for terminals, and wasmSpinner implements it
// for the browser.
type Spinner interface {
	Start(prefix string)
	StartWithElapsed(prefix string)
	Stop()
	StopWithSuccess(msg string)
}

// terminalSpinner draws its animation on stdout. If the output is not
// interactive, it prints one status line to stderr instead.
type terminalSpinner struct {
	stop         chan bool
	stopped      bool
	frameRate    time.Duration
	mu           sync.Mutex
	noColor      bool
	outputFormat string
	style        string // SpinnerStyleDefault or SpinnerStyleFancy
}

// NewSpinner returns a terminal spinner with the default style in both builds.
func NewSpinner(noColor bool) Spinner {
	return &terminalSpinner{
		stop:         make(chan bool, 1),
		frameRate:    100 * time.Millisecond,
		noColor:      noColor,
		outputFormat: "table", // default to table format for backward compatibility
		style:        SpinnerStyleDefault,
	}
}

// newNoOpSpinner returns a spinner that is already stopped.
// Safe to call Start(), Stop(), and StopWithSuccess() on.
// noColor is forwarded so StopWithSuccess respects the --no-color flag.
func newNoOpSpinner(noColor bool) *terminalSpinner {
	return &terminalSpinner{
		stop:         make(chan bool, 1),
		stopped:      true,
		outputFormat: GetOutputFormat(),
		noColor:      noColor,
	}
}

// NewSpinnerWithOutput is defined in spinner_native.go (non-WASM) and
// spinner_wasm.go (WASM).

func (s *terminalSpinner) Start(prefix string) {
	s.runLoop(prefix, nil)
}

// StartWithElapsed starts the spinner, appending "(Xs elapsed)" to the prefix each animation tick.
func (s *terminalSpinner) StartWithElapsed(prefix string) {
	start := time.Now()
	s.runLoop(prefix, &start)
}

// renderFrame returns the styled spinner character for frame index i.
func (s *terminalSpinner) renderFrame(i int) string {
	var chars []string
	switch s.style {
	case SpinnerStyleFancy:
		chars = spinnerCharsFancy
	default:
		chars = spinnerChars
	}

	frame := chars[i%len(chars)]

	if s.noColor {
		return frame
	}
	if s.style == SpinnerStyleFancy {
		colorFunc := spinnerColors[(i/len(chars))%len(spinnerColors)]
		return colorFunc(frame)
	}
	return color.CyanString(frame)
}

// nonInteractive reports whether the spinner's sink is non-interactive: a
// machine-readable output format, or output not attached to a TTY. In those
// sinks the carriage-return/clear-line escapes don't collapse anything, so the
// spinner emits a single plain status line rather than animating frame-by-frame.
func (s *terminalSpinner) nonInteractive() bool {
	return isMachineReadableFormat(s.outputFormat) || !IsTerminal()
}

// isMachineReadableFormat reports whether format is any non-table format
// (json/csv/xml/go-template) rather than table/empty.
func isMachineReadableFormat(format string) bool {
	return format != "" && format != "table"
}

// runLoop is the shared spinner goroutine logic. If startTime is non-nil,
// an elapsed duration is appended to the message on each tick.
func (s *terminalSpinner) runLoop(prefix string, startTime *time.Time) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	if s.nonInteractive() {
		fmt.Fprintf(os.Stderr, "%s\n", prefix)
		return
	}

	go func() {
		for i := 0; ; i++ {
			select {
			case <-s.stop:
				return
			default:
				s.mu.Lock()
				if s.stopped {
					s.mu.Unlock()
					return
				}

				styledFrame := s.renderFrame(i)

				msg := prefix
				if startTime != nil {
					elapsed := time.Since(*startTime).Truncate(time.Second)
					msg = fmt.Sprintf("%s (%s elapsed)", prefix, elapsed)
				}

				fmt.Printf("\r\033[K%s %s", styledFrame, msg)
				s.mu.Unlock()
				time.Sleep(s.frameRate)
			}
		}
	}()
}

func (s *terminalSpinner) Stop() {
	s.mu.Lock()

	if s.stopped {
		s.mu.Unlock()
		return
	}

	s.stopped = true
	s.mu.Unlock()
	s.stop <- true
	// Only the animated TTY path leaves a frame on stdout to clear; in a
	// non-interactive sink a bare clear sequence would just be junk in logs.
	if !s.nonInteractive() {
		fmt.Print("\r\033[K")
	}
}

func (s *terminalSpinner) StopWithSuccess(msg string) {
	s.Stop()
	if IsQuiet() {
		return
	}
	// Write success message to stderr for non-interactive sinks to avoid
	// corrupting machine-readable output streams.
	if s.nonInteractive() {
		writeSpinnerSuccess(os.Stderr, msg, s.noColor)
	} else {
		writeSpinnerSuccess(os.Stdout, msg, s.noColor)
	}
}

// writeSpinnerSuccess writes the success line of a stopped spinner to w.
func writeSpinnerSuccess(w io.Writer, msg string, noColor bool) {
	if noColor {
		fmt.Fprintf(w, "✓ %s\n", msg)
		return
	}
	fmt.Fprint(w, color.GreenString("✓ "))
	fmt.Fprintln(w, msg)
}

// shouldSuppressSpinner returns true when spinner output should be suppressed
// to avoid corrupting machine-readable output formats (csv, xml, json, yaml, etc.).
func shouldSuppressSpinner() bool {
	return shouldSuppressSpinnerForFormat(GetOutputFormat())
}

// shouldSuppressSpinnerForFormat checks a specific format string. Spinners are
// suppressed for any non-table format to avoid corrupting machine-readable output.
func shouldSuppressSpinnerForFormat(format string) bool {
	return IsQuiet() || isMachineReadableFormat(format)
}

func PrintResourceCreating(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Creating %s %s...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceProvisioning(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Provisioning %s %s...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.StartWithElapsed(msg)
	return spinner
}

func PrintResourceUpdating(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Updating %s %s...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceDeleting(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Deleting %s %s...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceListing(resourceType string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	msg := fmt.Sprintf("Listing %ss...", resourceType)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceGetting(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Getting %s %s details...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceGettingWithOutput(resourceType, uid string, noColor bool, outputFormat string) Spinner {
	if outputFormat == "" {
		outputFormat = GetOutputFormat()
	}
	if shouldSuppressSpinnerForFormat(outputFormat) {
		s := newNoOpSpinner(noColor)
		s.outputFormat = outputFormat
		return s
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Getting %s %s details...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, outputFormat)
	spinner.Start(msg)
	return spinner
}

func PrintListingResourceTags(resourceType, uid string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(uid, noColor)
	msg := fmt.Sprintf("Listing resource tags for %s %s...", resourceType, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintResourceValidating(resourceType string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	msg := fmt.Sprintf("Validating %s order...", resourceType)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintLoggingIn(noColor bool) Spinner {
	if IsQuiet() {
		return newNoOpSpinner(noColor)
	}
	msg := "Logging in to Megaport..."
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}

func PrintLoggingInWithOutput(noColor bool, outputFormat string) Spinner {
	if IsQuiet() {
		return newNoOpSpinner(noColor)
	}
	if outputFormat == "" {
		outputFormat = GetOutputFormat()
	}
	msg := "Logging in to Megaport..."
	spinner := NewSpinnerWithOutput(noColor, outputFormat)
	spinner.Start(msg)
	return spinner
}

func PrintCustomSpinner(action, resourceId string, noColor bool) Spinner {
	if shouldSuppressSpinner() {
		return newNoOpSpinner(noColor)
	}
	uidFormatted := FormatUID(resourceId, noColor)
	msg := fmt.Sprintf("%s %s...", action, uidFormatted)
	spinner := NewSpinnerWithOutput(noColor, GetOutputFormat())
	spinner.Start(msg)
	return spinner
}
