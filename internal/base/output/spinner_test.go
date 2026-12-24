//go:build !wasm

package output

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asTerminalSpinner returns s as a *terminalSpinner so that a test can read its fields.
func asTerminalSpinner(t *testing.T, s Spinner) *terminalSpinner {
	t.Helper()
	ts, ok := s.(*terminalSpinner)
	require.True(t, ok, "expected *terminalSpinner, got %T", s)
	return ts
}

func TestSpinner(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive spinner test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	spinner := asTerminalSpinner(t, NewSpinner(true))
	assert.NotNil(t, spinner)
	assert.Equal(t, 100*time.Millisecond, spinner.frameRate)
	assert.True(t, spinner.noColor)

	output := captureOutput(func() {
		spinner.Start("Testing spinner")
		time.Sleep(500 * time.Millisecond)
		spinner.Stop()
	})
	assert.NotEmpty(t, output)
}

func TestPrintResourceSpinners(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive resource spinner test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	tests := []struct {
		name         string
		function     func(string, string, bool) Spinner
		resourceType string
		uid          string
		noColor      bool
		expected     string
	}{
		{
			name:         "creating spinner",
			function:     PrintResourceCreating,
			resourceType: "Port",
			uid:          "port-123",
			noColor:      true,
			expected:     "Creating Port port-123...",
		},
		{
			name:         "updating spinner",
			function:     PrintResourceUpdating,
			resourceType: "Port",
			uid:          "port-123",
			noColor:      true,
			expected:     "Updating Port port-123...",
		},
		{
			name:         "deleting spinner",
			function:     PrintResourceDeleting,
			resourceType: "Port",
			uid:          "port-123",
			noColor:      true,
			expected:     "Deleting Port port-123...",
		},
		{
			name:         "getting spinner",
			function:     PrintResourceGetting,
			resourceType: "Port",
			uid:          "port-123",
			noColor:      true,
			expected:     "Getting Port port-123 details...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := captureOutput(func() {
				spinner := tt.function(tt.resourceType, tt.uid, tt.noColor)
				time.Sleep(200 * time.Millisecond)
				spinner.Stop()
			})
			assert.Contains(t, output, tt.expected)
		})
	}
}

func TestPrintResourceListing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive resource listing test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	output := captureOutput(func() {
		spinner := PrintResourceListing("Port", true)
		time.Sleep(200 * time.Millisecond)
		spinner.Stop()
	})
	assert.Contains(t, output, "Listing Ports...")
}

func TestPrintResourceProvisioning(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive provisioning test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	t.Run("shows provisioning message with elapsed time", func(t *testing.T) {
		output := captureOutput(func() {
			spinner := PrintResourceProvisioning("Port", "port-123", true)
			time.Sleep(200 * time.Millisecond)
			spinner.Stop()
		})
		assert.Contains(t, output, "Provisioning Port port-123...")
		assert.Contains(t, output, "elapsed")
	})

	t.Run("quiet mode returns no-op spinner", func(t *testing.T) {
		SetVerbosity("quiet")
		t.Cleanup(func() { ResetState() })
		spinner := PrintResourceProvisioning("Port", "port-123", true)
		assert.NotNil(t, spinner)
		assert.True(t, asTerminalSpinner(t, spinner).stopped)
	})
}

func TestStartWithElapsed(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive elapsed timer test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	t.Run("appends elapsed time to message", func(t *testing.T) {
		spinner := NewSpinner(true)
		output := captureOutput(func() {
			spinner.StartWithElapsed("Provisioning Port...")
			time.Sleep(1100 * time.Millisecond)
			spinner.Stop()
		})
		assert.Contains(t, output, "Provisioning Port...")
		assert.Contains(t, output, "elapsed")
	})

	t.Run("stop does not panic", func(t *testing.T) {
		spinner := NewSpinner(true)
		spinner.StartWithElapsed("Provisioning...")
		time.Sleep(50 * time.Millisecond)
		assert.NotPanics(t, spinner.Stop)
	})

	t.Run("already stopped spinner is a no-op", func(t *testing.T) {
		spinner := asTerminalSpinner(t, NewSpinner(true))
		spinner.stopped = true
		assert.NotPanics(t, func() { spinner.StartWithElapsed("test") })
	})

	t.Run("fancy style shows elapsed time", func(t *testing.T) {
		spinner := asTerminalSpinner(t, NewSpinner(true))
		spinner.style = SpinnerStyleFancy
		output := captureOutput(func() {
			spinner.StartWithElapsed("Provisioning...")
			time.Sleep(200 * time.Millisecond)
			spinner.Stop()
		})
		assert.Contains(t, output, "elapsed")
	})

	t.Run("non-table format writes a single plain line to stderr", func(t *testing.T) {
		spinner := NewSpinnerWithOutput(true, "json")
		// Capture stderr by redirecting os.Stderr
		r, w, _ := os.Pipe()
		oldStderr := os.Stderr
		os.Stderr = w
		spinner.StartWithElapsed("Provisioning...")
		time.Sleep(200 * time.Millisecond)
		spinner.Stop()
		w.Close()
		os.Stderr = oldStderr
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		out := buf.String()
		assert.Contains(t, out, "Provisioning...")
		assert.NotContains(t, out, "elapsed", "non-interactive sink must not animate the elapsed counter")
		assert.NotContains(t, out, "\r", "non-interactive sink must not emit carriage returns")
		assert.NotContains(t, out, "\x1b[K", "non-interactive sink must not emit clear-line escapes")
	})
}

func TestSpinnerStopWithSuccess(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive spinner stop test")
	}
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	output := captureOutput(func() {
		spinner := NewSpinner(true)
		spinner.Start("Testing")
		time.Sleep(200 * time.Millisecond)
		spinner.StopWithSuccess("Operation completed")
	})
	assert.Contains(t, output, "✓ Operation completed")
}

func TestShouldSuppressSpinner(t *testing.T) {
	t.Cleanup(func() { ResetState() })

	tests := []struct {
		name     string
		format   string
		quiet    bool
		expected bool
	}{
		{"table format", "table", false, false},
		{"empty format treated like table for spinner suppression", "", false, false},
		{"json format suppressed", "json", false, true},
		{"csv format suppressed", "csv", false, true},
		{"xml format suppressed", "xml", false, true},
		{"quiet mode suppressed", "table", true, true},
		{"quiet mode with csv", "csv", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			SetOutputFormat(tt.format)
			if tt.quiet {
				SetVerbosity("quiet")
			} else {
				SetVerbosity("normal")
			}
			assert.Equal(t, tt.expected, shouldSuppressSpinner())
		})
	}
}

func TestShouldSuppressSpinnerForFormat(t *testing.T) {
	// Ensure normal verbosity so IsQuiet() doesn't interfere.
	t.Cleanup(func() { ResetState() })
	SetVerbosity("normal")

	assert.False(t, shouldSuppressSpinnerForFormat("table"))
	assert.False(t, shouldSuppressSpinnerForFormat(""))
	assert.True(t, shouldSuppressSpinnerForFormat("json"))
	assert.True(t, shouldSuppressSpinnerForFormat("csv"))
	assert.True(t, shouldSuppressSpinnerForFormat("xml"))
}

// saveOutputFormat captures the current output format and registers a t.Cleanup
// to restore it, avoiding hard-coded assumptions about initial state.
func saveOutputFormat(t *testing.T) {
	t.Helper()
	orig := GetOutputFormat()
	t.Cleanup(func() { SetOutputFormat(orig) })
}

func TestSpinnerNoOpForCSV(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("csv")

	spinner := PrintResourceListing("test", true)
	// A no-op spinner is already stopped at creation
	assert.True(t, asTerminalSpinner(t, spinner).stopped, "spinner should be no-op (stopped) for csv format")
}

func TestSpinnerNoOpForXML(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("xml")

	spinner := PrintResourceGetting("test", "uid-123", true)
	assert.True(t, asTerminalSpinner(t, spinner).stopped, "spinner should be no-op (stopped) for xml format")
}

func TestSpinnerNoOpForJSON(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("json")

	spinner := PrintResourceListing("test", true)
	assert.True(t, asTerminalSpinner(t, spinner).stopped, "spinner should be no-op (stopped) for json format")
}

func TestSpinnerActiveForTable(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping spinner test in short mode")
	}
	saveOutputFormat(t)
	SetOutputFormat("table")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	spinner := PrintResourceListing("test", true)
	assert.False(t, asTerminalSpinner(t, spinner).stopped, "spinner should be active for table format")
	spinner.Stop()
}

func TestAllSpinnerFunctionsSuppressedForCSV(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("csv")

	spinners := []Spinner{
		PrintResourceCreating("test", "uid", true),
		PrintResourceProvisioning("test", "uid", true),
		PrintResourceUpdating("test", "uid", true),
		PrintResourceDeleting("test", "uid", true),
		PrintResourceListing("test", true),
		PrintResourceGetting("test", "uid", true),
		PrintResourceGettingWithOutput("test", "uid", true, "csv"),
		PrintListingResourceTags("test", "uid", true),
		PrintResourceValidating("test", true),
		PrintCustomSpinner("testing", "uid", true),
	}

	for i, s := range spinners {
		assert.True(t, asTerminalSpinner(t, s).stopped, "spinner %d should be no-op for csv format", i)
	}
}

// TestSpinnersNotSuppressedForTable covers the non-suppressed code paths in
// PrintListingResourceTags, PrintResourceValidating, and PrintCustomSpinner —
// specifically the GetOutputFormat() call and spinner creation that are only
// reached when the output format is "table" and a terminal is active.
func TestSpinnersNotSuppressedForTable(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping spinner test in short mode")
	}
	t.Cleanup(func() { ResetState() })
	SetOutputFormat("table")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	s1 := PrintListingResourceTags("Port", "uid-1", true)
	assert.False(t, asTerminalSpinner(t, s1).stopped, "PrintListingResourceTags should not be suppressed for table format")
	s1.Stop()

	s2 := PrintResourceValidating("VXC", true)
	assert.False(t, asTerminalSpinner(t, s2).stopped, "PrintResourceValidating should not be suppressed for table format")
	s2.Stop()

	s3 := PrintCustomSpinner("Syncing", "uid-2", true)
	assert.False(t, asTerminalSpinner(t, s3).stopped, "PrintCustomSpinner should not be suppressed for table format")
	s3.Stop()
}

// TestPrintResourceGettingWithOutput_EmptyFormatFallback covers the
// outputFormat = GetOutputFormat() fallback when an empty string is passed.
func TestPrintResourceGettingWithOutput_EmptyFormatFallback(t *testing.T) {
	t.Cleanup(func() { ResetState() })
	SetOutputFormat("csv") // suppresses spinner so the test is fast

	s := PrintResourceGettingWithOutput("Port", "uid-1", true, "")
	assert.True(t, asTerminalSpinner(t, s).stopped, "spinner should be suppressed when format falls back to csv")
	assert.Equal(t, "csv", asTerminalSpinner(t, s).outputFormat)
}

// TestPrintLoggingInWithOutput_EmptyFormatFallback covers the
// outputFormat = GetOutputFormat() fallback when an empty string is passed.
func TestPrintLoggingInWithOutput_EmptyFormatFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping spinner test in short mode")
	}
	t.Cleanup(func() { ResetState() })
	SetOutputFormat("table")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	s := PrintLoggingInWithOutput(true, "")
	assert.False(t, asTerminalSpinner(t, s).stopped, "login spinner should not be suppressed when format falls back to table")
	s.Stop()
}

func TestLoginSpinnersNotSuppressedForCSV(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping spinner test in short mode")
	}
	saveOutputFormat(t)
	SetOutputFormat("csv")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	// Login spinners should still show regardless of output format
	spinner := PrintLoggingIn(true)
	assert.False(t, asTerminalSpinner(t, spinner).stopped, "login spinner should not be suppressed for csv format")
	spinner.Stop()

	spinner2 := PrintLoggingInWithOutput(true, "csv")
	assert.False(t, asTerminalSpinner(t, spinner2).stopped, "login spinner with output should not be suppressed")
	spinner2.Stop()
}

func TestStopWithSuccessDoesNotWriteToStdoutForCSV(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("csv")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	spinner := PrintResourceListing("test", true)

	// Suppress stderr so StopWithSuccess doesn't leak into test output.
	oldStderr := os.Stderr
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	defer devNull.Close()
	os.Stderr = devNull
	defer func() { os.Stderr = oldStderr }()

	stdoutOutput := captureOutput(func() {
		spinner.StopWithSuccess("done")
	})
	assert.Empty(t, stdoutOutput, "StopWithSuccess should not write to stdout for csv format")
}

func TestStopWithSuccessDoesNotWriteToStdoutForXML(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("xml")
	orig := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(orig) })
	SetIsTerminal(true)

	spinner := PrintResourceGetting("test", "uid", true)

	oldStderr := os.Stderr
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	defer devNull.Close()
	os.Stderr = devNull
	defer func() { os.Stderr = oldStderr }()

	stdoutOutput := captureOutput(func() {
		spinner.StopWithSuccess("done")
	})
	assert.Empty(t, stdoutOutput, "StopWithSuccess should not write to stdout for xml format")
}

func TestNoOpSpinnerCarriesOutputFormat(t *testing.T) {
	saveOutputFormat(t)
	SetOutputFormat("csv")

	spinner := PrintResourceListing("test", true)
	assert.Equal(t, "csv", asTerminalSpinner(t, spinner).outputFormat, "no-op spinner should carry the output format")
}

// TestSpinnerNonTTYDoesNotAnimate guards ESD-1515: in a non-TTY sink the spinner
// must print its status message once with no per-frame animation and no bare
// carriage-return / clear-line escapes that would litter CI logs.
func TestSpinnerNonTTYDoesNotAnimate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive spinner test")
	}
	origTerm := isTerminalCached.Load()
	t.Cleanup(func() { SetIsTerminal(origTerm) })
	SetIsTerminal(false)

	const msg = "Validating Port order..."

	t.Run("Stop", func(t *testing.T) {
		out := captureStderr(t, func() {
			s := NewSpinner(true)
			s.Start(msg)
			time.Sleep(500 * time.Millisecond)
			s.Stop()
		})
		assert.Equal(t, 1, strings.Count(out, msg), "status message should appear exactly once, got: %q", out)
		assert.NotContains(t, out, "\r", "non-TTY output must not contain carriage returns")
		assert.NotContains(t, out, "\x1b[K", "non-TTY output must not contain clear-line escapes")
	})

	t.Run("StopWithSuccess", func(t *testing.T) {
		out := captureStderr(t, func() {
			s := NewSpinner(true)
			s.Start(msg)
			time.Sleep(500 * time.Millisecond)
			s.StopWithSuccess("Port order valid")
		})
		assert.Equal(t, 1, strings.Count(out, msg), "status message should appear exactly once, got: %q", out)
		assert.Contains(t, out, "✓ Port order valid", "final success line should still be emitted")
		assert.NotContains(t, out, "\r", "non-TTY output must not contain carriage returns")
		assert.NotContains(t, out, "\x1b[K", "non-TTY output must not contain clear-line escapes")
	})
}
