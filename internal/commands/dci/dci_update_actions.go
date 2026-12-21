package dci

import (
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

// The names of the flags that `dci update` changes.
const (
	nameFlagName                  = "name"
	serviceLevelReferenceFlagName = "service-level-reference"
)

// resolveDCIUpdate gets the fields that `dci update` changes from one input
// mode: JSON, flags, or prompts. utils.ResolveInput selects the mode and prints
// an error before it returns it.
func resolveDCIUpdate(cmd *cobra.Command, noColor bool) (*dciUpdate, error) {
	return utils.ResolveInput(utils.InputConfig[*dciUpdate]{
		ResourceName: "DCI",
		Cmd:          cmd,
		NoColor:      noColor,
		// Changed, not the value: an explicit empty reference is flag input.
		FlagsProvided: func() bool {
			return cmd.Flags().Changed(nameFlagName) || cmd.Flags().Changed(serviceLevelReferenceFlagName)
		},
		FromJSON:   processJSONUpdateDCIInput,
		FromFlags:  func() (*dciUpdate, error) { return processFlagUpdateDCIInput(cmd) },
		FromPrompt: func() (*dciUpdate, error) { return promptForUpdateDCIDetails(noColor) },
	})
}

// UpdateDCI changes the name, the service level reference, or both, of a DCI.
func UpdateDCI(cmd *cobra.Command, args []string, noColor bool) error {
	dciUID := args[0]
	update, err := resolveDCIUpdate(cmd, noColor)
	if err != nil {
		return err
	}

	ctx, cancel := utils.ContextFromCmdWithDefault(cmd, utils.DefaultMutationTimeout)
	defer cancel()

	client, err := config.Login(ctx)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}

	getSpinner := output.PrintResourceGetting("DCI", dciUID, noColor)

	original, err := getDCI(ctx, client, dciUID)

	getSpinner.Stop()

	if err != nil {
		return dciError("get DCI", dciUID, err, noColor)
	}

	req := &megaport.UpdateSolutionRequest{
		SolutionUID:           dciUID,
		Name:                  original.Name,
		ServiceLevelReference: original.ServiceLevelReference,
	}
	if update.Name != nil {
		req.Name = *update.Name
	}
	if update.ServiceLevelReference != nil {
		req.ServiceLevelReference = *update.ServiceLevelReference
	}

	updateSpinner := output.PrintResourceUpdating("DCI", dciUID, noColor)

	err = client.SolutionService.UpdateSolution(ctx, req)

	updateSpinner.Stop()

	if err != nil {
		return dciError("update DCI", dciUID, err, noColor)
	}

	output.PrintResourceUpdated("DCI", dciUID, noColor)

	showUpdatedDCI(ctx, client, original, noColor)
	return nil
}
