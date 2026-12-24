//go:build js && wasm

package megaport

import (
	"testing"

	"github.com/megaport/megaport-cli/internal/wasm"
	"github.com/stretchr/testify/assert"
)

// TestReadOnlyModulesRegistered verifies the read-only status, topology, and
// product modules are wired into the WASM command tree (ESD-1283). Each is
// invoked with --help so no network call is made; an unregistered command would
// instead surface an "unknown command" error. Cases are help-only by design so
// they share the global rootCmd without leaking flag state between subtests.
func TestReadOnlyModulesRegistered(t *testing.T) {
	cases := []struct {
		name string
		args []string
		// usage is the command path cobra echoes in the "Usage:" block; it
		// tracks the command structure rather than drift-prone help prose.
		usage string
	}{
		{"status", []string{"megaport-cli", "status", "--help"}, "megaport-cli status"},
		{"topology", []string{"megaport-cli", "topology", "--help"}, "megaport-cli topology"},
		{"product", []string{"megaport-cli", "product", "--help"}, "megaport-cli product"},
		{"product list", []string{"megaport-cli", "product", "list", "--help"}, "megaport-cli product list"},
		{"product get-type", []string{"megaport-cli", "product", "get-type", "--help"}, "megaport-cli product get-type"},
		{"product availability", []string{"megaport-cli", "product", "availability", "--help"}, "Usage:\n  megaport-cli product availability"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wasm.ResetOutputBuffers()
			_ = ExecuteWithArgs(tc.args)
			out := wasm.GetCapturedOutput()
			assert.NotContains(t, out, "unknown command", "%v should be a registered command", tc.args)
			assert.Contains(t, out, tc.usage, "%v help should show its usage path", tc.args)
		})
	}
}

// TestAccountPartnerAdminModulesRegistered verifies the users, managed-account,
// and billing-market modules are wired into the WASM command tree (ESD-1287).
// Like the read-only check above, each case is help-only so no network call is
// made and subtests can share the global rootCmd without leaking flag state.
func TestAccountPartnerAdminModulesRegistered(t *testing.T) {
	cases := []struct {
		name string
		args []string
		// usage anchors on the "Usage:" block so a parent's "Example usage"
		// prose can't satisfy the match for a removed subcommand.
		usage string
	}{
		{"users", []string{"megaport-cli", "users", "--help"}, "Usage:\n  megaport-cli users"},
		{"users list", []string{"megaport-cli", "users", "list", "--help"}, "Usage:\n  megaport-cli users list"},
		{"managed-account", []string{"megaport-cli", "managed-account", "--help"}, "Usage:\n  megaport-cli managed-account"},
		{"managed-account list", []string{"megaport-cli", "managed-account", "list", "--help"}, "Usage:\n  megaport-cli managed-account list"},
		{"billing-market", []string{"megaport-cli", "billing-market", "--help"}, "Usage:\n  megaport-cli billing-market"},
		{"billing-market get", []string{"megaport-cli", "billing-market", "get", "--help"}, "Usage:\n  megaport-cli billing-market get"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wasm.ResetOutputBuffers()
			_ = ExecuteWithArgs(tc.args)
			out := wasm.GetCapturedOutput()
			// An unregistered command falls back to root help, which lacks
			// this command's Usage: block, so Contains is the real check.
			assert.Contains(t, out, tc.usage, "%v should be registered and show its usage path", tc.args)
		})
	}
}

// TestDCIModuleRegistered verifies the dci module is wired into the WASM command
func TestDCIModuleRegistered(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		usage string
	}{
		{"dci", []string{"megaport-cli", "dci", "--help"}, "Usage:\n  megaport-cli dci"},
		{"dci buy", []string{"megaport-cli", "dci", "buy", "--help"}, "Usage:\n  megaport-cli dci buy"},
		{"dci list", []string{"megaport-cli", "dci", "list", "--help"}, "Usage:\n  megaport-cli dci list"},
		{"dci get", []string{"megaport-cli", "dci", "get", "--help"}, "Usage:\n  megaport-cli dci get"},
		{"dci status", []string{"megaport-cli", "dci", "status", "--help"}, "Usage:\n  megaport-cli dci status"},
		{"dci cancel", []string{"megaport-cli", "dci", "cancel", "--help"}, "Usage:\n  megaport-cli dci cancel"},
		{"dci lock", []string{"megaport-cli", "dci", "lock", "--help"}, "Usage:\n  megaport-cli dci lock"},
		{"dci unlock", []string{"megaport-cli", "dci", "unlock", "--help"}, "Usage:\n  megaport-cli dci unlock"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wasm.ResetOutputBuffers()
			_ = ExecuteWithArgs(tc.args)
			out := wasm.GetCapturedOutput()
			assert.Contains(t, out, tc.usage, "%v should be registered and show its usage path", tc.args)
		})
	}
}
