package dci

import (
	"fmt"

	"github.com/megaport/megaport-cli/internal/base/cmdbuilder"
	"github.com/spf13/cobra"
)

const exampleDCIUID = "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d"

// AddCommandsTo builds the dci commands and adds them to the root command.
func AddCommandsTo(rootCmd *cobra.Command) {
	dciCmd := cmdbuilder.NewCommand("dci", "List and view Data Centre Interconnects (DCIs) in the Megaport API").
		WithLongDesc("List and view Data Centre Interconnects (DCIs) in the Megaport API.\n\nA DCI is two Ports joined by one VXC. Megaport orders, prices, bills, and cancels a DCI as one item. Use these commands to list your DCIs, get the details of a DCI, and check its status.").
		WithExample("megaport-cli dci list").
		WithExample("megaport-cli dci get [dciUID]").
		WithExample("megaport-cli dci status [dciUID]").
		WithRootCmd(rootCmd).
		Build()

	dciCmd.AddCommand(
		buildListCmd(rootCmd),
		buildGetCmd(rootCmd),
		buildStatusCmd(rootCmd),
	)

	rootCmd.AddCommand(dciCmd)
}

func buildListCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("list", "List all DCIs").
		WithOutputFormatRunFunc(ListDCIs).
		WithFlag("name", "", "Filter DCIs by name (partial match)").
		WithBoolFlag("include-inactive", false, "Include cancelled DCIs").
		WithIntFlag("limit", 0, "Maximum number of results to display (0 = unlimited)").
		WithLongDesc("List all DCIs of your company in the Megaport API.\n\nThis command shows the UID, name, term, active state, lock state, and service level reference of each DCI. By default, only active DCIs are shown.").
		WithOptionalFlag("name", "Filter DCIs by name (partial match)").
		WithOptionalFlag("include-inactive", "Include cancelled DCIs").
		WithOptionalFlag("limit", "Maximum number of results to display (0 = unlimited)").
		WithExample("megaport-cli dci list").
		WithExample("megaport-cli dci list --name \"Sydney\"").
		WithExample("megaport-cli dci list --include-inactive").
		WithExample("megaport-cli dci list --limit 10").
		WithRootCmd(rootCmd).
		WithAliases([]string{"ls"}).
		Build()
}

func buildGetCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("get", "Get details for a single DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithOutputFormatRunFunc(GetDCI).
		WithWatchFlags().
		WithLongDesc("Get details for a single DCI from the Megaport API.\n\nThis command shows the DCI, its term and price, and the UIDs of its Ports and VXC. You need to provide the UID of the DCI as an argument.").
		WithExample(fmt.Sprintf("megaport-cli dci get %s", exampleDCIUID)).
		WithExample(fmt.Sprintf("megaport-cli dci get %s --output json", exampleDCIUID)).
		WithExample(fmt.Sprintf("megaport-cli dci get %s --watch", exampleDCIUID)).
		WithImportantNote("The table and XML output leave out some fields. Use --output json or --output csv to see all fields").
		WithRootCmd(rootCmd).
		WithAliases([]string{"show"}).
		Build()
}

func buildStatusCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("status", "Check the provisioning status of a DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithOutputFormatRunFunc(GetDCIStatus).
		WithWatchFlags().
		WithLongDesc("Check the provisioning status of a DCI through the Megaport API.\n\nThis command shows only the status information of a DCI. The API calculates the status of a DCI from the status of its Ports and VXC.").
		WithExample(fmt.Sprintf("megaport-cli dci status %s", exampleDCIUID)).
		WithExample(fmt.Sprintf("megaport-cli dci status %s --watch", exampleDCIUID)).
		WithExample(fmt.Sprintf("megaport-cli dci status %s --watch --interval 10s", exampleDCIUID)).
		WithRootCmd(rootCmd).
		WithAliases([]string{"st"}).
		Build()
}
