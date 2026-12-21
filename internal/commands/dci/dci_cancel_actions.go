package dci

import (
	"context"
	"errors"
	"fmt"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

const (
	forceFlagName               = "force"
	cancellationReasonFlagName  = "cancellation-reason"
	cancellationCommentFlagName = "cancellation-comment"
)

// CancelDCI cancels a DCI: both Ports and the VXC. Without --force, it shows the
// early termination fee and asks the user to confirm before it cancels.
func CancelDCI(cmd *cobra.Command, args []string, noColor bool) error {
	dciUID := args[0]

	force, _ := cmd.Flags().GetBool(forceFlagName)
	reason, _ := cmd.Flags().GetString(cancellationReasonFlagName)
	comment, _ := cmd.Flags().GetString(cancellationCommentFlagName)
	if err := validation.ValidateDCICancellation(reason, comment); err != nil {
		output.PrintError("%v", noColor, err)
		return exitcodes.NewUsageError(err)
	}

	ctx, cancel := utils.ContextFromCmdWithDefault(cmd, utils.DefaultMutationTimeout)
	defer cancel()

	client, err := config.Login(ctx)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}

	// Read the DCI before the confirmation, so the command never asks the user
	// to confirm the cancellation of a Solution that is not a DCI.
	dci, err := readDCIForChange(ctx, client, dciUID, noColor)
	if err != nil {
		return err
	}

	if !force {
		if err := confirmDCICancellation(ctx, client, dci, noColor); err != nil {
			return err
		}
		// The time that the user takes at the confirmation does not count
		// against the timeout of the cancellation.
		cancel()
		ctx, cancel = utils.ContextFromCmdWithDefault(cmd, utils.DefaultMutationTimeout)
		defer cancel()
	}

	req := &megaport.CancelSolutionRequest{
		SolutionUID:         dciUID,
		CancellationReason:  reason,
		CancellationComment: comment,
	}

	spinner := output.PrintCustomSpinner("Cancelling DCI", dciUID, noColor)

	// No retry: a second cancel request after a timeout can fail on a DCI that
	// the first request already cancelled.
	err = client.SolutionService.CancelSolution(ctx, req)

	spinner.Stop()

	if err != nil {
		return dciError("cancel DCI", dciUID, err, noColor)
	}

	output.PrintSuccess("DCI cancelled %s\nBoth Ports and the VXC are cancelled immediately", noColor, output.FormatUID(dciUID, noColor))
	return nil
}

// confirmDCICancellation shows the early termination fee of a DCI, then asks the
// user to confirm the cancellation. It returns a Cancelled error when the user
// declines. A failed read of the fee does not stop the command: the user then
// decides without the amount.
func confirmDCICancellation(ctx context.Context, client *megaport.Client, dci *megaport.Solution, noColor bool) error {
	feeSpinner := output.PrintCustomSpinner("Getting the early termination fee of DCI", dci.UID, noColor)

	charges, err := client.SolutionService.GetSolutionCancellationCharges(ctx, dci.UID)

	feeSpinner.Stop()

	question := fmt.Sprintf("Are you sure you want to cancel DCI %s? This cancels both Ports and the VXC", dci.UID)
	switch fee, known := dciCancellationFee(charges); {
	case err != nil:
		output.PrintWarning("Could not get the early termination fee: %v", noColor, err)
		output.PrintWarning("The cancellation can charge an early termination fee", noColor)
	case !known:
		output.PrintWarning("Your company cannot see pricing, so the early termination fee is not shown. The cancellation can charge a fee", noColor)
	case fee == "":
		output.PrintInfo("No early termination fee applies to this cancellation", noColor)
	default:
		output.PrintWarning("%s", noColor, dciCancellationFeeDetail(charges, fee))
		question = fmt.Sprintf("Are you sure you want to cancel DCI %s and pay the early termination fee of %s? This cancels both Ports and the VXC", dci.UID, fee)
	}

	if !utils.ConfirmPrompt(question, noColor) {
		output.PrintInfo("The DCI was not cancelled", noColor)
		return exitcodes.New(exitcodes.Cancelled, errors.New("cancelled by user"))
	}
	return nil
}
