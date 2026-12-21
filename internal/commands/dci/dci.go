package dci

import (
	"fmt"
	"strings"

	"github.com/megaport/megaport-cli/internal/base/cmdbuilder"
	"github.com/megaport/megaport-cli/internal/validation"
	"github.com/spf13/cobra"
)

const (
	exampleDCIUID = "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d"

	dciRootLongDesc = `Buy, list, view, lock, unlock, and update Data Centre Interconnects (DCIs) in the Megaport API.

A DCI is two Ports joined by one VXC. Megaport orders, prices, bills, locks, and cancels a DCI as one item. Use these commands to buy a DCI, list your DCIs, get the details of a DCI, check its status, lock and unlock it, and change its name or service level reference.`

	dciBuyLongDesc = `Buy a DCI through the Megaport API.

This command orders a Port at each end and a VXC between them as one item. The speed of the DCI is the rate limit of the VXC. Both Ports take the smallest Port speed that can carry the DCI speed and that both locations offer. Both Ports and the VXC take the same term and auto-renew setting. The command prints the UID of the new DCI.`

	dciBuyJSONExample = `{
  "name": "My DCI",
  "aEndLocationId": 123,
  "bEndLocationId": 456,
  "speed": 10000,
  "term": 12,
  "autoRenewTerm": true,
  "serviceLevelReference": "PO-1234",
  "aEndDiversityZone": "blue",
  "bEndDiversityZone": "red"
}`

	dciListLongDesc = `List all DCIs of your company in the Megaport API.

This command shows the UID, name, term, active state, lock state, and service level reference of each DCI. By default, only active DCIs are shown.`

	dciGetLongDesc = `Get details for a single DCI from the Megaport API.

This command shows the DCI, its term and price, and the UIDs of its Ports and VXC. You need to provide the UID of the DCI as an argument.`

	dciStatusLongDesc = `Check the provisioning status of a DCI through the Megaport API.

This command shows only the status information of a DCI. The API calculates the status of a DCI from the status of its Ports and VXC.`

	dciUpdateLongDesc = `Update a DCI in the Megaport API.

This command changes the name, the service level reference, or both. A flag or a JSON field that you leave out keeps its current value. An empty service level reference clears it. The command shows the changes after the update.`

	dciLockLongDesc = `Lock a DCI, so that nobody can change or cancel it until it is unlocked.

This command locks the DCI (its two Ports and its VXC) as one item. You cannot lock or unlock a Port or VXC of a DCI on its own. If the DCI is already locked, the command makes no change.`

	dciUnlockLongDesc = `Unlock a DCI, so that it can be changed or cancelled again.

This command unlocks the DCI (its two Ports and its VXC) as one item. If the DCI is not locked, the command makes no change.`

	dciUpdateJSONExample = `{
  "name": "Updated DCI",
  "serviceLevelReference": "PO-5678"
}`
)

// dciExample returns an example command line for a dci subcommand.
func dciExample(args string) string {
	return "megaport-cli dci " + args
}

// AddCommandsTo builds the dci commands and adds them to the root command.
func AddCommandsTo(rootCmd *cobra.Command) {
	dciCmd := cmdbuilder.NewCommand("dci", "Buy, list, view, lock, unlock, and update Data Centre Interconnects (DCIs) in the Megaport API").
		WithLongDesc(dciRootLongDesc).
		WithExample(dciExample("list")).
		WithExample(dciExample("get [dciUID]")).
		WithExample(dciExample("status [dciUID]")).
		WithExample(dciExample("buy --interactive")).
		WithExample(dciExample(`update [dciUID] --name "Updated DCI"`)).
		WithExample(dciExample(`lock [dciUID]`)).
		WithExample(dciExample(`unlock [dciUID]`)).
		WithRootCmd(rootCmd).
		Build()

	dciCmd.AddCommand(
		buildBuyCmd(rootCmd),
		buildListCmd(rootCmd),
		buildGetCmd(rootCmd),
		buildStatusCmd(rootCmd),
		buildUpdateCmd(rootCmd),
		buildLockCmd(rootCmd),
		buildUnlockCmd(rootCmd),
	)

	rootCmd.AddCommand(dciCmd)
}

func buildBuyCmd(rootCmd *cobra.Command) *cobra.Command {
	terms := validation.FormatIntSlice(validation.ValidDCIContractTerms)
	speeds := validation.FormatIntSlice(validation.ValidDCISpeeds)
	zones := strings.Join(validation.ValidDiversityZones, ", ")

	return cmdbuilder.NewCommand("buy", "Buy a DCI through the Megaport API").
		WithColorAwareRunFunc(BuyDCI).
		WithInteractiveFlag().
		WithNoWaitFlag().
		WithBuyConfirmFlags().
		WithDCICreationFlags().
		WithJSONConfigFlags().
		WithLongDesc(dciBuyLongDesc).
		WithDocumentedRequiredFlag("name", "The name of the DCI").
		WithDocumentedRequiredFlag("a-end-location-id", "The ID of the location of the A-End Port").
		WithDocumentedRequiredFlag("b-end-location-id", "The ID of the location of the B-End Port").
		WithDocumentedRequiredFlag("speed", fmt.Sprintf("The speed of the DCI in Mbps (%s)", speeds)).
		WithDocumentedRequiredFlag("term", fmt.Sprintf("The term of the DCI (%s months)", terms)).
		WithOptionalFlag("auto-renew", "Whether to renew the term automatically").
		WithOptionalFlag("service-level-reference", fmt.Sprintf("A service level reference for the DCI (maximum %d characters)", validation.MaxDCIServiceLevelReferenceLength)).
		WithOptionalFlag("a-end-diversity-zone", fmt.Sprintf("The diversity zone for the A-End Port (%s)", zones)).
		WithOptionalFlag("b-end-diversity-zone", fmt.Sprintf("The diversity zone for the B-End Port (%s)", zones)).
		WithExample(dciExample("buy --interactive")).
		WithExample(dciExample(`buy --name "My DCI" --a-end-location-id 123 --b-end-location-id 456 --speed 10000 --term 12`)).
		WithExample(dciExample(`buy --name "My DCI" --a-end-location-id 123 --b-end-location-id 456 --speed 10000 --term 12 --auto-renew --service-level-reference "PO-1234"`)).
		WithExample(dciExample(`buy --json '{"name":"My DCI","aEndLocationId":123,"bEndLocationId":456,"speed":10000,"term":12}'`)).
		WithExample(dciExample("buy --json-file ./dci-config.json")).
		WithJSONExample(dciBuyJSONExample).
		WithImportantNote("Required flags (name, a-end-location-id, b-end-location-id, speed, term) can be skipped when using --interactive, --json, or --json-file").
		WithImportantNote("If you omit the diversity zone of a Port, Megaport selects the diversity zone").
		WithImportantNote("The A-End and the B-End must be in different locations").
		WithImportantNote("Both locations must offer a Port that can carry the speed. The command checks this before it places the order").
		WithImportantNote("The Ports of a DCI can be larger than the DCI speed. The confirmation shows the Port speed before you order. Without a confirmation, the command prints the Port speed before it orders").
		WithRootCmd(rootCmd).
		WithConditionalRequirements("name", "a-end-location-id", "b-end-location-id", "speed", "term").
		Build()
}

func buildListCmd(rootCmd *cobra.Command) *cobra.Command {
	const (
		nameDesc            = "Filter DCIs by name (partial match)"
		includeInactiveDesc = "Include cancelled DCIs"
		limitDesc           = "Maximum number of results to display (0 = unlimited)"
	)

	return cmdbuilder.NewCommand("list", "List all DCIs").
		WithOutputFormatRunFunc(ListDCIs).
		WithFlag("name", "", nameDesc).
		WithBoolFlag("include-inactive", false, includeInactiveDesc).
		WithIntFlag("limit", 0, limitDesc).
		WithLongDesc(dciListLongDesc).
		WithOptionalFlag("name", nameDesc).
		WithOptionalFlag("include-inactive", includeInactiveDesc).
		WithOptionalFlag("limit", limitDesc).
		WithExample(dciExample("list")).
		WithExample(dciExample(`list --name "Sydney"`)).
		WithExample(dciExample("list --include-inactive")).
		WithExample(dciExample("list --limit 10")).
		WithRootCmd(rootCmd).
		WithAliases([]string{"ls"}).
		Build()
}

func buildGetCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("get", "Get details for a single DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithOutputFormatRunFunc(GetDCI).
		WithWatchFlags().
		WithLongDesc(dciGetLongDesc).
		WithExample(dciExample("get " + exampleDCIUID)).
		WithExample(dciExample("get " + exampleDCIUID + " --output json")).
		WithExample(dciExample("get " + exampleDCIUID + " --watch")).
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
		WithLongDesc(dciStatusLongDesc).
		WithExample(dciExample("status " + exampleDCIUID)).
		WithExample(dciExample("status " + exampleDCIUID + " --watch")).
		WithExample(dciExample("status " + exampleDCIUID + " --watch --interval 10s")).
		WithRootCmd(rootCmd).
		WithAliases([]string{"st"}).
		Build()
}

func buildUpdateCmd(rootCmd *cobra.Command) *cobra.Command {
	slrDesc := fmt.Sprintf(
		"The new service level reference (maximum %d characters). An empty value clears it",
		validation.MaxDCIServiceLevelReferenceLength,
	)

	return cmdbuilder.NewCommand("update", "Update the name or the service level reference of a DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithColorAwareRunFunc(UpdateDCI).
		WithInteractiveFlag().
		WithDCIUpdateFlags().
		WithJSONConfigFlags().
		WithLongDesc(dciUpdateLongDesc).
		WithOptionalFlag(nameFlagName, "The new name of the DCI").
		WithOptionalFlag(serviceLevelReferenceFlagName, slrDesc).
		WithExample(dciExample("update " + exampleDCIUID + " --interactive")).
		WithExample(dciExample(`update ` + exampleDCIUID + ` --name "Updated DCI"`)).
		WithExample(dciExample(`update ` + exampleDCIUID + ` --service-level-reference "PO-5678"`)).
		WithExample(dciExample(`update ` + exampleDCIUID + ` --service-level-reference ""`)).
		WithExample(dciExample(`update ` + exampleDCIUID + ` --json '{"name":"Updated DCI","serviceLevelReference":"PO-5678"}'`)).
		WithExample(dciExample("update " + exampleDCIUID + " --json-file ./update-dci-config.json")).
		WithJSONExample(dciUpdateJSONExample).
		WithImportantNote("At least one update flag must be provided when not using --interactive, --json, or --json-file").
		WithImportantNote(`To clear the service level reference, give an empty value: --service-level-reference "". The interactive mode cannot clear it`).
		WithImportantNote("The name cannot be empty").
		WithImportantNote("The API refuses to update a locked DCI").
		WithImportantNote("The API refuses a change of the service level reference while the DCI is inactive or one of its Ports or its VXC is locked").
		WithRootCmd(rootCmd).
		WithConditionalRequirements("at_least_one:" + nameFlagName + "," + serviceLevelReferenceFlagName).
		Build()
}

func buildLockCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("lock", "Lock a DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithColorAwareRunFunc(LockDCI).
		WithLongDesc(dciLockLongDesc).
		WithExample(dciExample("lock " + exampleDCIUID)).
		WithImportantNote("You cannot lock a cancelled DCI").
		WithRootCmd(rootCmd).
		Build()
}

func buildUnlockCmd(rootCmd *cobra.Command) *cobra.Command {
	return cmdbuilder.NewCommand("unlock", "Unlock a DCI").
		WithArgs(cobra.ExactArgs(1)).
		WithColorAwareRunFunc(UnlockDCI).
		WithLongDesc(dciUnlockLongDesc).
		WithExample(dciExample("unlock " + exampleDCIUID)).
		WithRootCmd(rootCmd).
		Build()
}
