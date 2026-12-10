package utils

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

const (
	// DefaultRequestTimeout is the default context timeout for standard API requests.
	DefaultRequestTimeout = 90 * time.Second

	// DefaultProvisionTimeout is the default wait time for provisioning operations
	// (buy, update commands that wait for the resource to become ready).
	DefaultProvisionTimeout = 10 * time.Minute

	// DefaultMutationTimeout is the default context timeout for buy/update/delete
	// commands that may take longer than the standard request timeout.
	DefaultMutationTimeout = 15 * time.Minute

	// DefaultWatchTimeout is the default timeout for watch mode loops.
	// Watch mode monitors resource status which can take 15+ minutes during
	// provisioning, so this is set generously. Users can override with --timeout.
	DefaultWatchTimeout = 30 * time.Minute
)

// ContextFromCmd creates a context with timeout from the command's --timeout flag.
// If no timeout flag is set or the duration is zero or negative, defaults to 90 seconds.
func ContextFromCmd(cmd *cobra.Command) (context.Context, context.CancelFunc) {
	return ContextFromCmdWithDefault(cmd, DefaultRequestTimeout)
}

// ContextFromCmdWithDefault creates a context with timeout from the command's
// --timeout flag, falling back to defaultTimeout when the flag is not set or
// is zero or negative. Use this for long-running operations (e.g. provisioning)
// where the operation-appropriate default differs from the global 90-second default.
func ContextFromCmdWithDefault(cmd *cobra.Command, defaultTimeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), TimeoutFromCmd(cmd, defaultTimeout))
}

// ValidateTimeoutFlag rejects an explicitly supplied --timeout that is not
// positive. An unset flag is valid: each command falls back to its own default.
// Only an explicit zero or negative value (e.g. --timeout 0) is an error, since
// silently substituting a default for it would hide the user's mistake.
func ValidateTimeoutFlag(cmd *cobra.Command) error {
	if cmd == nil || !cmd.Flags().Changed("timeout") {
		return nil
	}
	if val, err := cmd.Flags().GetDuration("timeout"); err == nil && val <= 0 {
		return fmt.Errorf("--timeout must be greater than 0, got %s", val)
	}
	return nil
}

// TimeoutFromCmd returns the effective timeout duration from the command's
// --timeout flag, falling back to defaultTimeout when the flag is not set or is
// zero or negative. Use it when you need the duration itself rather than a
// context (e.g. to start a fresh context with the same configured timeout).
func TimeoutFromCmd(cmd *cobra.Command, defaultTimeout time.Duration) time.Duration {
	if cmd != nil {
		if val, err := cmd.Flags().GetDuration("timeout"); err == nil && val > 0 {
			return val
		}
	}
	return defaultTimeout
}
