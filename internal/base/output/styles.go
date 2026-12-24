package output

import (
	"regexp"

	"github.com/fatih/color"
)

// ansiColorRe is a pre-compiled regex for stripping ANSI color codes.
var ansiColorRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// FormatUID returns the UID in cyan, or unchanged if noColor is true.
func FormatUID(uid string, noColor bool) string {
	if noColor {
		return uid
	}
	return color.CyanString(uid)
}

// FormatOldValue returns the previous value of a changed field in yellow,
// or unchanged if noColor is true.
func FormatOldValue(value string, noColor bool) string {
	if noColor {
		return value
	}
	return color.New(color.FgYellow).Sprint(value)
}

// FormatNewValue returns the new value of a changed field in green,
// or unchanged if noColor is true.
func FormatNewValue(value string, noColor bool) string {
	if noColor {
		return value
	}
	return color.New(color.FgGreen).Sprint(value)
}

// StripANSIColors removes all ANSI color escape codes from s.
func StripANSIColors(s string) string {
	return ansiColorRe.ReplaceAllString(s, "")
}
