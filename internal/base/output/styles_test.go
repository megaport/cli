package output

import (
	"testing"

	"github.com/fatih/color"
	"github.com/stretchr/testify/assert"
)

// forceColor enables fatih/color ANSI output during non-TTY test runs
// and restores the previous global setting when the test finishes.
// Note: Do not use t.Parallel() in tests calling forceColor, as color.NoColor is global.
func forceColor(t *testing.T) {
	t.Helper()
	old := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = old })
}

func TestSimpleColorFormatters(t *testing.T) {
	forceColor(t)

	tests := []struct {
		name        string
		fn          func(string, bool) string
		input       string
		wantPlain   string
		wantColored string
	}{
		{
			name:        "FormatUID uses cyan",
			fn:          FormatUID,
			input:       "port-123",
			wantPlain:   "port-123",
			wantColored: "\x1b[36mport-123\x1b[0m",
		},
		{
			name:        "FormatOldValue uses yellow",
			fn:          FormatOldValue,
			input:       "100Mbps",
			wantPlain:   "100Mbps",
			wantColored: "\x1b[33m100Mbps\x1b[0m",
		},
		{
			name:        "FormatNewValue uses green",
			fn:          FormatNewValue,
			input:       "1000Mbps",
			wantPlain:   "1000Mbps",
			wantColored: "\x1b[32m1000Mbps\x1b[0m",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// noColor = true returns plain unstyled text
			plain := tc.fn(tc.input, true)
			assert.Equal(t, tc.wantPlain, plain)

			// noColor = false applies expected ANSI sequence and strips back to plain
			colored := tc.fn(tc.input, false)
			assert.Equal(t, tc.wantColored, colored)
			assert.Equal(t, tc.wantPlain, StripANSIColors(colored))
		})
	}
}

func TestStripANSIColors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "multiple standard colors",
			input: "\x1b[31mRed\x1b[0m \x1b[32mGreen\x1b[0m",
			want:  "Red Green",
		},
		{
			name:  "compound bold and bright cyan (spinner style)",
			input: "\x1b[96;1m⠋\x1b[0m Loading...",
			want:  "⠋ Loading...",
		},
		{
			name:  "plain string without ANSI codes",
			input: "port-123",
			want:  "port-123",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, StripANSIColors(tc.input))
		})
	}
}
