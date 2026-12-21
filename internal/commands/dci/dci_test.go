package dci

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testDCIUID = "dci-uid-1"

func TestModule(t *testing.T) {
	module := NewModule()
	assert.Equal(t, "dci", module.Name())

	root := &cobra.Command{Use: "megaport-cli"}
	module.RegisterCommands(root)

	dciCmd, _, err := root.Find([]string{"dci"})
	require.NoError(t, err)
	assert.Equal(t, "dci", dciCmd.Name())

	var names []string
	for _, sub := range dciCmd.Commands() {
		// The command builder adds a hidden docs subcommand to every group.
		if !sub.Hidden {
			names = append(names, sub.Name())
		}
	}
	assert.ElementsMatch(t, []string{"buy", "list", "get", "status", "update", "lock", "unlock", "cancel"}, names)
}

func TestDCICommandFlags(t *testing.T) {
	tests := []struct {
		command string
		flags   []string
	}{
		{"buy", []string{
			"name", "a-end-location-id", "b-end-location-id", "speed", "term", "auto-renew",
			"service-level-reference", "a-end-diversity-zone", "b-end-diversity-zone",
			"interactive", "json", "json-file", "no-wait", "yes",
		}},
		{"list", []string{"name", "include-inactive", "limit"}},
		{"get", []string{"watch", "interval"}},
		{"status", []string{"watch", "interval"}},
		{"update", []string{"name", "service-level-reference", "interactive", "json", "json-file"}},
		{"cancel", []string{"force", "cancellation-reason", "cancellation-comment"}},
	}

	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			cmd := newDCICommand(t, tt.command)
			for _, flag := range tt.flags {
				assert.NotNil(t, cmd.Flags().Lookup(flag), "flag --%s", flag)
			}
		})
	}

	t.Run("cancel has -f for --force", func(t *testing.T) {
		flag := newDCICommand(t, "cancel").Flags().ShorthandLookup("f")
		require.NotNil(t, flag)
		assert.Equal(t, "force", flag.Name)
	})
}

func TestDCICommandArgs(t *testing.T) {
	for _, name := range []string{"get", "status", "update", "lock", "unlock", "cancel"} {
		t.Run(name, func(t *testing.T) {
			cmd := newDCICommand(t, name)
			assert.Error(t, cmd.Args(cmd, []string{}))
			assert.NoError(t, cmd.Args(cmd, []string{testDCIUID}))
			assert.Error(t, cmd.Args(cmd, []string{testDCIUID, "extra"}))
		})
	}
}

// newDCICommand returns the real dci subcommand, so a test uses the flags the
// command builder registers.
func newDCICommand(t *testing.T, name string) *cobra.Command {
	t.Helper()
	root := &cobra.Command{Use: "megaport-cli"}
	AddCommandsTo(root)
	cmd, _, err := root.Find([]string{"dci", name})
	require.NoError(t, err)
	require.Equal(t, name, cmd.Name())
	return cmd
}
