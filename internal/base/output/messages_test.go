//go:build !wasm

package output

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func captureOutput(f func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	f()

	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, err := io.Copy(&buf, r)
	if err != nil {
		panic(fmt.Sprintf("Failed to copy from pipe: %v", err))
	}
	return buf.String()
}

func TestPrintSuccess(t *testing.T) {
	tests := []struct {
		name             string
		format           string
		args             []interface{}
		noColor          bool
		expectedContains string
	}{
		{
			name:             "with color",
			format:           "Test %s message",
			args:             []interface{}{"success"},
			noColor:          false,
			expectedContains: "Test success message",
		},
		{
			name:             "without color",
			format:           "Test %s message",
			args:             []interface{}{"success"},
			noColor:          true,
			expectedContains: "✓ Test success message",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := captureStderr(t, func() {
				PrintSuccess(tt.format, tt.noColor, tt.args...)
			})
			assert.Contains(t, output, tt.expectedContains)
		})
	}
}

func TestPrintResourceSuccess(t *testing.T) {
	tests := []struct {
		name         string
		resourceType string
		action       string
		uid          string
		noColor      bool
		expected     string
	}{
		{
			name:         "action with -ed suffix",
			resourceType: "Port",
			action:       "created",
			uid:          "port-123",
			noColor:      true,
			expected:     "✓ Port created port-123\n",
		},
		{
			name:         "action without -ed suffix",
			resourceType: "Port",
			action:       "create",
			uid:          "port-123",
			noColor:      true,
			expected:     "✓ Port created port-123\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := captureStderr(t, func() {
				PrintResourceSuccess(tt.resourceType, tt.action, tt.uid, tt.noColor)
			})
			assert.Equal(t, tt.expected, output)
		})
	}
}

func TestPrintResourceCreated(t *testing.T) {
	output := captureStderr(t, func() {
		PrintResourceCreated("Port", "port-123", true)
	})
	assert.Equal(t, "✓ Port created port-123\n", output)
}

func TestPrintResourceUpdated(t *testing.T) {
	output := captureStderr(t, func() {
		PrintResourceUpdated("Port", "port-123", true)
	})
	assert.Equal(t, "✓ Port updated port-123\n", output)
}

func TestPrintResourceDeleted(t *testing.T) {
	output := captureStderr(t, func() {
		PrintResourceDeleted("Port", "port-123", true)
	})
	assert.Equal(t, "✓ Port deleted port-123\nThe resource will be deleted immediately\n", output)
}

func TestPrintError(t *testing.T) {
	output := captureStderr(t, func() {
		PrintError("Test %s message", true, "error")
	})
	assert.Equal(t, "✗ Test error message\n", output)

	output = captureStderr(t, func() {
		PrintError("Test %s message", false, "error")
	})
	assert.Contains(t, output, "Test error message")
}

func TestPrintWarning(t *testing.T) {
	output := captureStderr(t, func() {
		PrintWarning("Test %s message", true, "warning")
	})
	assert.Equal(t, "⚠ Test warning message\n", output)

	output = captureStderr(t, func() {
		PrintWarning("Test %s message", false, "warning")
	})
	assert.Contains(t, output, "Test warning message")
}

func TestPrintInfo(t *testing.T) {
	output := captureStderr(t, func() {
		PrintInfo("Test %s message", true, "info")
	})
	assert.Equal(t, "ℹ Test info message\n", output)

	output = captureStderr(t, func() {
		PrintInfo("Test %s message", false, "info")
	})
	assert.Contains(t, output, "Test info message")
}

// TestOutputFormatConcurrency verifies that concurrent reads and writes to the
// output config via GetOutputFormat, SetVerbosity, and the Print* helpers do
// not cause data races. Unlike tests that only vary a single field, this one
// has odd-numbered goroutines write Format while even-numbered goroutines write
// Verbosity — exercising concurrent writes to different fields simultaneously.
// Run with: go test -race ./internal/base/output/...
func TestOutputFormatConcurrency(t *testing.T) {
	const goroutines = 10
	const iterations = 50

	orig := GetOutputConfig()
	t.Cleanup(func() { ApplyOutputConfig(orig) })

	// Seed both fields that goroutines will cycle through so assertions
	// cannot observe a value from a previous test.
	SetOutputFormat("table")
	SetVerbosity("normal")

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				if id%2 == 0 {
					// Even goroutines write Format.
					if j%2 == 0 {
						SetOutputFormat("json")
					} else {
						SetOutputFormat("table")
					}
				} else {
					// Odd goroutines write Verbosity — different field, same mutex.
					if j%2 == 0 {
						SetVerbosity("quiet")
					} else {
						SetVerbosity("normal")
					}
				}

				// All goroutines read back through the struct — any lost write
				// or torn read will be caught by the race detector.
				cfg := GetOutputConfig()
				assert.Contains(t, []string{"json", "table"}, cfg.Format)
				assert.Contains(t, []string{"quiet", "normal"}, cfg.Verbosity)

				// Exercise Print* helpers that read the config.
				PrintSuccess("concurrent %d", true, id)
				PrintError("concurrent %d", true, id)
				PrintWarning("concurrent %d", true, id)
				PrintInfo("concurrent %d", true, id)

				// Exercise spinner creation which also reads the config.
				s := PrintResourceListing("Port", true)
				s.Stop()
			}
		}(i)
	}

	wg.Wait()
}
