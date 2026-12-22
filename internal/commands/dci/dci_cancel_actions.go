package dci

import (
	"context"
	"errors"
	"fmt"
	"net/http"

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

	// Refuse here what the API refuses, so the command never shows a fee or
	// asks the user to confirm a cancellation that cannot be made.
	if err := checkDCICanBeCancelled(dci); err != nil {
		output.PrintError("%v", noColor, err)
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
		switch {
		case dciErrorHasStatus(err, http.StatusConflict):
			// The API answers 409 when it cannot complete the cancel. The DCI stays
			// active, but an API bug can leave some of its services cancelled.
			err = fmt.Errorf("the cancellation did not finish and the DCI is still active. Some of its services are possibly cancelled. Run the command again to finish the cancellation: %w", err)
		case dciRequestMayHaveWorked(err):
			// A timeout, a server error, or a broken connection does not show if
			// the API cancelled the DCI. Do not send the user to `dci status`:
			// it shows DECOMMISSIONED when one service is gone and the DCI is
			// still active. A second run is safe: the command refuses a cancelled
			// DCI, and the API does not charge a second fee.
			err = fmt.Errorf("the result is not known, and the DCI is possibly cancelled. Run 'megaport-cli dci cancel %s' again. If the DCI is cancelled, the command tells you: %w", dciUID, err)
		}
		return dciError("cancel DCI", dciUID, err, noColor)
	}

	output.PrintSuccess("DCI cancelled %s\nBoth Ports and the VXC are cancelled immediately", noColor, output.FormatUID(dciUID, noColor))
	return nil
}

// checkDCICanBeCancelled returns an error for a DCI that the API refuses to
// cancel: one that is already cancelled, or one that is locked.
func checkDCICanBeCancelled(dci *megaport.Solution) error {
	if !dci.Active {
		return fmt.Errorf("DCI %s is already cancelled", dci.UID)
	}
	if dci.Locked {
		return fmt.Errorf("DCI %s is locked, unlock it before you cancel it", dci.UID)
	}
	return nil
}

// confirmDCICancellation shows the early termination fee of a DCI, then asks the
// user to confirm the cancellation. It returns a Cancelled error when the user
// declines. A failed read of the fee does not stop the command: the user then
// decides without the amount.
//
// The question always says what the user must know about the fee, because the
// quiet mode hides the lines printed before it.
func confirmDCICancellation(ctx context.Context, client *megaport.Client, dci *megaport.Solution, noColor bool) error {
	feeSpinner := output.PrintCustomSpinner("Getting the early termination fee of DCI", dci.UID, noColor)

	charges, err := client.SolutionService.GetSolutionCancellationCharges(ctx, dci.UID)

	feeSpinner.Stop()

	const scope = "This cancels both Ports and the VXC"
	unknownFeeQuestion := fmt.Sprintf("Are you sure you want to cancel DCI %s? The early termination fee is not known, and the cancellation can charge a fee. %s", dci.UID, scope)

	var question string
	switch fee, known := dciCancellationFee(charges); {
	case dciErrorHasStatus(err, http.StatusConflict):
		// The API answers 409 once a cancellation has terminated the billing of the
		// DCI or charged its fee, but did not finish. A DCI with no fee can get it
		// too, so do not say that a fee was charged. The API does not charge a
		// second fee when the cancellation runs again.
		output.PrintWarning("An earlier cancellation of this DCI started but did not finish", noColor)
		question = fmt.Sprintf("An earlier cancellation of DCI %s started but did not finish. To finish it does not charge a second early termination fee. Do you want to finish the cancellation? %s", dci.UID, scope)
	case err != nil:
		output.PrintWarning("Could not get the early termination fee: %v", noColor, err)
		question = unknownFeeQuestion
	case !known:
		output.PrintWarning("Your company cannot see pricing, so the early termination fee is not shown", noColor)
		question = unknownFeeQuestion
	case fee == "":
		output.PrintInfo("No early termination fee applies to this cancellation", noColor)
		question = fmt.Sprintf("Are you sure you want to cancel DCI %s? %s", dci.UID, scope)
	default:
		output.PrintWarning("%s", noColor, dciCancellationFeeDetail(charges, fee))
		question = fmt.Sprintf("Are you sure you want to cancel DCI %s and pay the early termination fee of %s? %s", dci.UID, fee, scope)
	}

	if !utils.ConfirmPrompt(question, noColor) {
		return exitcodes.New(exitcodes.Cancelled, errors.New("the DCI was not cancelled, because the confirmation was declined"))
	}
	return nil
}
