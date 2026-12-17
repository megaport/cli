package dci

import (
	"fmt"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

// The names of the flags that `dci update` reads.
const (
	interactiveFlagName           = "interactive"
	jsonFlagName                  = "json"
	jsonFileFlagName              = "json-file"
	nameFlagName                  = "name"
	serviceLevelReferenceFlagName = "service-level-reference"
)

// updateInputMode is the input mode of one `dci update` call.
type updateInputMode int

const (
	inputModeNone updateInputMode = iota
	inputModeJSON
	inputModeFlags
	inputModeInteractive
)

// selectUpdateInputMode checks the flag combination and returns the input
// mode. The rules are those of utils.ResolveInput: --interactive cannot be
// combined with other input, and JSON input is used before flag input.
func selectUpdateInputMode(cmd *cobra.Command) (updateInputMode, error) {
	flags := cmd.Flags()

	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	interactive, _ := flags.GetBool(interactiveFlagName)
	jsonStr, _ := flags.GetString(jsonFlagName)
	jsonFile, _ := flags.GetString(jsonFileFlagName)

	if err := utils.CheckInteractiveConflict(interactive, utils.HasConflictingInputFlags(cmd)); err != nil {
		return inputModeNone, err
	}

	switch {
	case jsonStr != "" || jsonFile != "":
		return inputModeJSON, nil
	case flags.Changed(nameFlagName) || flags.Changed(serviceLevelReferenceFlagName):
		return inputModeFlags, nil
	case interactive:
		return inputModeInteractive, nil
	default:
		return inputModeNone, exitcodes.NewUsageError(errNoDCIUpdateField)
	}
}

// resolveDCIUpdate gets the fields that `dci update` changes from one input
// mode: JSON, flags, or prompts. It prints an error before it returns it.
func resolveDCIUpdate(cmd *cobra.Command, noColor bool) (*dciUpdate, error) {
	mode, err := selectUpdateInputMode(cmd)
	if err != nil {
		output.PrintError("%v", noColor, err)
		return nil, err
	}

	var update *dciUpdate
	switch mode {
	case inputModeJSON:
		output.PrintInfo("Using JSON input", noColor)
		jsonStr, _ := cmd.Flags().GetString(jsonFlagName)
		jsonFile, _ := cmd.Flags().GetString(jsonFileFlagName)
		update, err = processJSONUpdateDCIInput(jsonStr, jsonFile)
	case inputModeFlags:
		output.PrintInfo("Using flag input", noColor)
		update, err = processFlagUpdateDCIInput(cmd)
	case inputModeInteractive:
		output.PrintInfo("Starting interactive mode", noColor)
		update, err = promptForUpdateDCIDetails(noColor)
	default:
		err = fmt.Errorf("unknown input mode: %d", mode)
	}

	if err != nil {
		output.PrintError("Failed to process input: %v", noColor, err)
		return nil, err
	}
	return update, nil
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
