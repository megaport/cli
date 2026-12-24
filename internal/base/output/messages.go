package output

import (
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
)

func SetOutputFormat(format string) {
	updateOutputConfig(func(c *OutputConfig) { c.Format = format })
}

// GetOutputFormat returns the currently active output format (e.g. "table", "json").
func GetOutputFormat() string {
	outputCfgMu.RLock()
	defer outputCfgMu.RUnlock()
	return outputCfg.Format
}

// PrintSuccess, PrintError, PrintWarning, PrintInfo are defined in:
// - messages_native.go for non-WASM builds
// - messages_wasm.go for WASM builds

func PrintSuccessWithOutput(format string, noColor bool, outputFormat string, args ...interface{}) {
	if IsQuiet() {
		return
	}
	msg := fmt.Sprintf(format, args...)
	if outputFormat == "json" {
		if noColor {
			fmt.Fprintf(os.Stderr, "✓ %s\n", msg)
		} else {
			fmt.Fprint(os.Stderr, color.GreenString("✓ "))
			fmt.Fprintln(os.Stderr, msg)
		}
	} else {
		if noColor {
			fmt.Printf("✓ %s\n", msg)
		} else {
			fmt.Print(color.GreenString("✓ "))
			fmt.Println(msg)
		}
	}
}

func PrintResourceSuccess(resourceType, action, uid string, noColor bool) {
	if IsQuiet() {
		return
	}
	uidFormatted := FormatUID(uid, noColor)
	if strings.HasSuffix(action, "ed") {
		PrintSuccess("%s %s %s", noColor, resourceType, action, uidFormatted)
	} else {
		PrintSuccess("%s %sd %s", noColor, resourceType, action, uidFormatted)
	}
}

func PrintResourceCreated(resourceType, uid string, noColor bool) {
	if IsQuiet() {
		return
	}
	PrintSuccess("%s created %s", noColor, resourceType, FormatUID(uid, noColor))
}

func PrintResourceUpdated(resourceType, uid string, noColor bool) {
	if IsQuiet() {
		return
	}
	PrintSuccess("%s updated %s", noColor, resourceType, FormatUID(uid, noColor))
}

func PrintResourceDeleted(resourceType, uid string, noColor bool) {
	if IsQuiet() {
		return
	}
	msg := fmt.Sprintf("%s deleted %s\nThe resource will be deleted immediately", resourceType, FormatUID(uid, noColor))
	PrintSuccess(msg, noColor)
}

// PrintVerbose prints a debug message only when verbose mode is active.
func PrintVerbose(format string, noColor bool, args ...interface{}) {
	if !IsVerbose() {
		return
	}
	msg := fmt.Sprintf(format, args...)
	if GetOutputFormat() == "json" {
		if noColor {
			fmt.Fprintf(os.Stderr, "[DEBUG] %s\n", msg)
		} else {
			fmt.Fprint(os.Stderr, color.HiBlackString("[DEBUG] "))
			fmt.Fprintln(os.Stderr, msg)
		}
	} else {
		if noColor {
			fmt.Printf("[DEBUG] %s\n", msg)
		} else {
			fmt.Print(color.HiBlackString("[DEBUG] "))
			fmt.Println(msg)
		}
	}
}
