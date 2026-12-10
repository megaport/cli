package dci

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

func ListDCIs(cmd *cobra.Command, _ []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)
	ctx, cancel, client, err := utils.LoginClient(cmd, 90*time.Second, config.Login)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}
	defer cancel()

	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	name, _ := cmd.Flags().GetString("name")
	includeInactive, _ := cmd.Flags().GetBool("include-inactive")
	limit, _ := cmd.Flags().GetInt("limit")

	spinner := output.PrintResourceListing("DCI", noColor)

	solutions, err := client.SolutionService.ListSolutions(ctx, &megaport.ListSolutionsRequest{IncludeInactive: includeInactive})

	spinner.Stop()

	if err != nil {
		output.PrintError("Failed to list DCIs: %v", noColor, err)
		return fmt.Errorf("failed to list DCIs: %w", err)
	}

	// The API lists every type of Solution. Keep the DCIs, and apply the name filter.
	name = strings.ToLower(name)
	dcis := utils.Filter(solutions, func(s *megaport.SolutionSummary) bool {
		return s != nil && s.Type == megaport.SolutionTypeDCI &&
			strings.Contains(strings.ToLower(s.Name), name)
	})

	return utils.ApplyLimitAndPrint(dcis, limit, outputFormat, noColor,
		"No DCIs found.", printDCIList)
}

func GetDCI(cmd *cobra.Command, args []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)

	dciUID := args[0]

	if watch, _ := cmd.Flags().GetBool("watch"); watch {
		return utils.WatchResource(cmd, "DCI", dciUID, noColor, outputFormat, config.Login,
			func(pollCtx context.Context, client *megaport.Client) (string, error) {
				dci, err := getDCI(pollCtx, client, dciUID)
				if err != nil {
					return "", wrapDCIError(dciUID, err)
				}
				billable, billableErr := client.SolutionService.GetSolutionBillable(pollCtx, dciUID)
				billable = billableOrWarn(dci, billable, billableErr, noColor)
				// WatchLoop prints a returned error, so do not print it here.
				return dci.ProvisioningStatus, printDCI(dci, billable, outputFormat, noColor)
			})
	}

	ctx, cancel, client, err := utils.LoginClient(cmd, 90*time.Second, config.Login)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}
	defer cancel()

	spinner := output.PrintResourceGetting("DCI", dciUID, noColor)

	dci, err := getDCI(ctx, client, dciUID)
	var billable *megaport.SolutionBillable
	var billableErr error
	if err == nil {
		billable, billableErr = client.SolutionService.GetSolutionBillable(ctx, dciUID)
	}

	spinner.Stop()

	if err != nil {
		return dciError("get DCI", dciUID, err, noColor)
	}

	return showDCI(dci, billable, billableErr, outputFormat, noColor)
}

func GetDCIStatus(cmd *cobra.Command, args []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)

	dciUID := args[0]

	if watch, _ := cmd.Flags().GetBool("watch"); watch {
		return utils.WatchResource(cmd, "DCI", dciUID, noColor, outputFormat, config.Login,
			func(pollCtx context.Context, client *megaport.Client) (string, error) {
				dci, err := getDCI(pollCtx, client, dciUID)
				if err != nil {
					return "", wrapDCIError(dciUID, err)
				}
				err = printDCIStatus(dci, outputFormat, noColor)
				return dci.ProvisioningStatus, err
			})
	}

	ctx, cancel, client, err := utils.LoginClient(cmd, 90*time.Second, config.Login)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}
	defer cancel()

	spinner := output.PrintResourceGetting("DCI", dciUID, noColor)

	dci, err := getDCI(ctx, client, dciUID)

	spinner.Stop()

	if err != nil {
		return dciError("get DCI status", dciUID, err, noColor)
	}

	return printDCIStatus(dci, outputFormat, noColor)
}

// dciListHint ends an error about a UID that is not a DCI of the company.
const dciListHint = "run 'megaport-cli dci list' to see your DCIs"

// getDCI reads a Solution and checks it is a DCI, so a dci command never acts
// on a Solution of another type.
func getDCI(ctx context.Context, client *megaport.Client, uid string) (*megaport.Solution, error) {
	solution, err := client.SolutionService.GetSolution(ctx, uid)
	if err != nil {
		return nil, err
	}
	if solution == nil {
		return nil, fmt.Errorf("no DCI found with UID: %s — %s", uid, dciListHint)
	}
	if solution.Type != megaport.SolutionTypeDCI {
		return nil, fmt.Errorf("%s is a %s, not a DCI — %s", uid, solution.Type, dciListHint)
	}
	return solution, nil
}

// billableOrWarn returns the term and price of a DCI. A failed read of the term
// and price (billableErr) does not stop the command: the DCI is still useful,
// so billableOrWarn prints a warning and returns nil. Call it only when no
// spinner runs, so the warning does not mix with a spinner frame.
func billableOrWarn(dci *megaport.Solution, billable *megaport.SolutionBillable, billableErr error, noColor bool) *megaport.SolutionBillable {
	if billableErr != nil {
		output.PrintWarning("Failed to get the term and price of DCI %s: %v", noColor, dci.UID, billableErr)
		return nil
	}
	return billable
}

// showDCI prints a DCI with its term and price. It prints an error if the
// print fails. See billableOrWarn for billableErr.
func showDCI(dci *megaport.Solution, billable *megaport.SolutionBillable, billableErr error, outputFormat string, noColor bool) error {
	billable = billableOrWarn(dci, billable, billableErr, noColor)
	if err := printDCI(dci, billable, outputFormat, noColor); err != nil {
		output.PrintError("Failed to print DCI: %v", noColor, err)
		return fmt.Errorf("failed to print DCI: %w", err)
	}
	return nil
}

// wrapDCIError adds a hint to an API error about one DCI. The watch polls use
// it directly, because WatchLoop prints the error. It gives its own
// hint for a DCI that is not found, because the hint of utils.WrapAPIError
// names a 'dcis' command that does not exist.
func wrapDCIError(uid string, err error) error {
	if isDCINotFound(err) {
		return fmt.Errorf("DCI %q not found — %s: %w", uid, dciListHint, err)
	}
	return utils.WrapAPIError(err, "DCI", uid)
}

func isDCINotFound(err error) bool {
	var apiErr *megaport.ErrorResponse
	return errors.As(err, &apiErr) && apiErr.Response != nil && apiErr.Response.StatusCode == http.StatusNotFound
}

// dciError reports a failed action on one DCI, such as "get DCI". It adds a
// hint to the error, prints the error, and returns it for the caller to return.
func dciError(action, uid string, err error, noColor bool) error {
	err = wrapDCIError(uid, err)
	output.PrintError("Failed to %s: %v", noColor, action, err)
	return fmt.Errorf("failed to %s: %w", action, err)
}
