//go:build js && wasm

package output

import (
	"os"
	"path/filepath"
	"syscall/js"
	"testing"

	"github.com/megaport/megaport-cli/internal/wasm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWasmSpinner_StopWithSuccess verifies the wasmSpinner implementation
// writes the success message to the captured output buffer.
func TestWasmSpinner_StopWithSuccess(t *testing.T) {
	t.Cleanup(func() {
		ResetState()
		wasm.WasmOutputBuffer.Reset()
	})
	wasm.WasmOutputBuffer.Reset()
	SetVerbosity("normal")

	spinner := NewSpinnerWithOutput(true, "table")
	spinner.StopWithSuccess("Successfully logged in to Megaport")

	assert.Contains(t, wasm.WasmOutputBuffer.String(), "Successfully logged in to Megaport")
}

// TestWasmSpinner_StopWithSuccess_LiteralPercent is a regression test for the
// fix where msg was passed as PrintSuccess's format string: a literal "%" in
// caller-supplied text must render as-is, not as a missing fmt verb.
func TestWasmSpinner_StopWithSuccess_LiteralPercent(t *testing.T) {
	t.Cleanup(func() {
		ResetState()
		wasm.WasmOutputBuffer.Reset()
	})
	wasm.WasmOutputBuffer.Reset()
	SetVerbosity("normal")

	spinner := NewSpinnerWithOutput(true, "table")
	spinner.StopWithSuccess("Progress: 100% complete")

	output := wasm.WasmOutputBuffer.String()
	assert.Contains(t, output, "Progress: 100% complete")
	assert.NotContains(t, output, "%!")
}

// TestWasmSpinner_StopWithSuccess_Quiet verifies quiet mode still
// suppresses the success message for the WASM spinner.
func TestWasmSpinner_StopWithSuccess_Quiet(t *testing.T) {
	t.Cleanup(func() {
		ResetState()
		wasm.WasmOutputBuffer.Reset()
	})
	wasm.WasmOutputBuffer.Reset()
	SetVerbosity("quiet")

	spinner := NewSpinnerWithOutput(true, "table")
	spinner.StopWithSuccess("done")

	assert.Empty(t, wasm.WasmOutputBuffer.String(), "StopWithSuccess should produce no output in quiet mode")
}

// TestWasmSpinner_StopWithSuccess_MachineFormat verifies that machine-readable
// formats send the success line to stderr. The line must not become the entire
// captured response of a command that reports no other output.
func TestWasmSpinner_StopWithSuccess_MachineFormat(t *testing.T) {
	for _, format := range []string{"json", "csv", "xml"} {
		t.Run(format, func(t *testing.T) {
			t.Cleanup(func() {
				ResetState()
				wasm.WasmOutputBuffer.Reset()
			})
			wasm.WasmOutputBuffer.Reset()
			SetVerbosity("normal")

			// os.Pipe is not available on js/wasm, so capture stderr in a file.
			path := filepath.Join(t.TempDir(), "stderr")
			f, err := os.Create(path)
			require.NoError(t, err)
			oldStderr := os.Stderr
			os.Stderr = f
			NewSpinnerWithOutput(true, format).StopWithSuccess("Operation completed")
			os.Stderr = oldStderr
			require.NoError(t, f.Close())

			got, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, "✓ Operation completed\n", string(got))
			assert.Empty(t, wasm.WasmOutputBuffer.String())
		})
	}
}

// TestWasmSpinner_JavaScriptCalls verifies the calls to the JavaScript spinner:
// StartWithElapsed sends the plain message, Stop runs once, and Start does
// nothing after Stop.
func TestWasmSpinner_JavaScriptCalls(t *testing.T) {
	var started, stopped []string
	record := func(name string, calls *[]string) {
		orig := js.Global().Get(name)
		fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
			*calls = append(*calls, args[0].String())
			return "spinner-1"
		})
		js.Global().Set(name, fn)
		t.Cleanup(func() {
			js.Global().Set(name, orig)
			fn.Release()
		})
	}
	record("wasmStartSpinner", &started)
	record("wasmStopSpinner", &stopped)

	spinner := NewSpinnerWithOutput(true, "table")
	spinner.StartWithElapsed("Provisioning...")
	spinner.Stop()
	spinner.Stop()
	spinner.Start("too late")

	assert.Equal(t, []string{"Provisioning..."}, started)
	assert.Equal(t, []string{"spinner-1"}, stopped)
}
