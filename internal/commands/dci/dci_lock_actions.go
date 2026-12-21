package dci

import (
	"context"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/spf13/cobra"
)

// setDCILock locks or unlocks a DCI. It makes no change when the DCI already has that state.
func setDCILock(cmd *cobra.Command, dciUID string, lock bool, noColor bool) error {
	verb := "lock"
	state := "locked"
	action := "Locking"
	if !lock {
		verb = "unlock"
		state = "unlocked"
		action = "Unlocking"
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

	if original.Locked == lock {
		output.PrintInfo("DCI %s is already %s", noColor, output.FormatUID(dciUID, noColor), state)
		return nil
	}

	lockSpinner := output.PrintCustomSpinner(action+" DCI", dciUID, noColor)

	err = utils.WithRetry(ctx, func(ctx context.Context) error {
		if lock {
			return client.SolutionService.LockSolution(ctx, dciUID)
		}
		return client.SolutionService.UnlockSolution(ctx, dciUID)
	})

	lockSpinner.Stop()

	if err != nil {
		return dciError(verb+" DCI", dciUID, err, noColor)
	}

	output.PrintSuccess("DCI %s %s", noColor, output.FormatUID(dciUID, noColor), state)

	showUpdatedDCI(ctx, client, original, noColor)
	return nil
}

// LockDCI locks a DCI and its Ports and VXC as one item.
func LockDCI(cmd *cobra.Command, args []string, noColor bool) error {
	return setDCILock(cmd, args[0], true, noColor)
}

// UnlockDCI unlocks a DCI and its Ports and VXC as one item.
func UnlockDCI(cmd *cobra.Command, args []string, noColor bool) error {
	return setDCILock(cmd, args[0], false, noColor)
}
