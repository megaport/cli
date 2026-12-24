package dci

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"syscall"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/clients"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

func buildDCIRequest(cmd *cobra.Command, noColor bool) (*megaport.BuyDCIRequest, error) {
	return utils.ResolveInput(utils.InputConfig[*megaport.BuyDCIRequest]{
		ResourceName: "DCI",
		Cmd:          cmd,
		NoColor:      noColor,
		FlagsProvided: func() bool {
			return cmd.Flags().Changed("name") || cmd.Flags().Changed("a-end-location-id") ||
				cmd.Flags().Changed("b-end-location-id") || cmd.Flags().Changed("speed") ||
				cmd.Flags().Changed("term")
		},
		FromJSON:   processJSONDCIInput,
		FromFlags:  func() (*megaport.BuyDCIRequest, error) { return processFlagDCIInput(cmd) },
		FromPrompt: func() (*megaport.BuyDCIRequest, error) { return promptForDCIDetails(noColor) },
	})
}

func BuyDCI(cmd *cobra.Command, _ []string, noColor bool) error {
	// The prompts use no context. The timeout starts after the input is
	// complete, so the time that the user takes at the prompts does not count.
	req, err := buildDCIRequest(cmd, noColor)
	if err != nil {
		return err
	}

	ctx, cancel := utils.ContextFromCmdWithDefault(cmd, utils.DefaultMutationTimeout)
	defer cancel()

	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	noWait, _ := cmd.Flags().GetBool("no-wait")
	// Only the order submission is wrapped in WithOrderOnceRetry below, so the SDK
	// must not also poll for provisioning: a 429 raised during polling would
	// otherwise re-submit the order. Provisioning is awaited separately afterwards.
	req.WaitForProvision = false

	client, err := config.Login(ctx)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}

	// Select the Port speed, and refuse a speed that the locations cannot carry,
	// before the confirmation. The command then never asks the user to confirm
	// an order that cannot be placed.
	ends, portSpeed, err := selectDCIPortSpeed(ctx, client, req)
	if err != nil {
		output.PrintError("%v", noColor, err)
		return err
	}
	req.PortSpeed = portSpeed

	jsonStr, _ := cmd.Flags().GetString("json")
	jsonFile, _ := cmd.Flags().GetString("json-file")
	yes, _ := cmd.Flags().GetBool("yes")
	if !yes && jsonStr == "" && jsonFile == "" {
		details := []utils.BuyConfirmDetail{
			{Key: "Name", Value: req.Name},
			{Key: "A-End Location", Value: ends[0].location()},
			{Key: "B-End Location", Value: ends[1].location()},
			{Key: "Speed", Value: fmt.Sprintf("%d Mbps", req.RateLimit)},
			{Key: "Port Speed", Value: fmt.Sprintf("%d Mbps", req.PortSpeed)},
			{Key: "Term", Value: fmt.Sprintf("%d months", req.Term)},
			{Key: "Auto-Renew", Value: output.FormatBool(req.AutoRenewTerm)},
			{Key: "A-End Diversity Zone", Value: ends[0].zoneLabel()},
			{Key: "B-End Diversity Zone", Value: ends[1].zoneLabel()},
		}
		if req.ServiceLevelReference != "" {
			details = append(details, utils.BuyConfirmDetail{Key: "Service Level Reference", Value: req.ServiceLevelReference})
		}
		if !utils.BuyConfirmPrompt("DCI", details, noColor) {
			output.PrintInfo("Purchase cancelled", noColor)
			return exitcodes.New(exitcodes.Cancelled, fmt.Errorf("cancelled by user"))
		}
		// The time that the user takes at the confirmation does not count
		// against the timeout of the order and the wait.
		cancel()
		ctx, cancel = utils.ContextFromCmdWithDefault(cmd, utils.DefaultMutationTimeout)
		defer cancel()
	} else {
		// No confirmation shows what the command selected, so print it.
		output.PrintInfo("Ordering DCI %q at %d Mbps with %d Mbps Ports. A-End diversity zone: %s. B-End diversity zone: %s",
			noColor, req.Name, req.RateLimit, req.PortSpeed,
			ends[0].zoneLabel(), ends[1].zoneLabel())
	}

	var spinner *output.Spinner
	if noWait {
		spinner = output.PrintResourceCreating("DCI", req.Name, noColor)
	} else {
		spinner = output.PrintResourceProvisioning("DCI", req.Name, noColor)
	}

	var resp *megaport.BuyDCIResponse
	if err = utils.WithOrderOnceRetry(ctx, func(ctx context.Context) error {
		var e error
		resp, e = client.SolutionService.BuyDCI(ctx, req)
		return e
	}); err != nil {
		spinner.Stop()
		if errors.Is(err, megaport.ErrDCIOrderResponseMissingSolution) {
			// The SDK returns this error after the API accepts the order.
			return dciOrderedWithoutUID(req.Name, noColor)
		}
		if dciRequestMayHaveWorked(err) {
			return dciOrderResultUnknown(req.Name, err, noColor)
		}
		output.PrintError("Failed to buy DCI: %v", noColor, err)
		return err
	}

	// The order call returned no error, so the API accepted the order. A
	// response with no UID, or no response, does not change that.
	if resp == nil || resp.SolutionUID == "" {
		spinner.Stop()
		return dciOrderedWithoutUID(req.Name, noColor)
	}

	uid := resp.SolutionUID

	if !noWait {
		// A --timeout from the user bounds the wait. Without one, the default cap applies.
		capWait := !cmd.Flags().Changed("timeout")
		if err := waitForDCIProvision(ctx, client, req.Name, uid, capWait); err != nil {
			spinner.Stop()
			return dciWaitError(uid, err, noColor)
		}
	}

	spinner.Stop()
	output.PrintResourceCreated("DCI", uid, noColor)
	return nil
}

// dciOrderedWithoutUID reports an order that the API accepted without a UID in
// the response. The message tells the user not to order again, because the
// first order is billed.
func dciOrderedWithoutUID(name string, noColor bool) error {
	err := fmt.Errorf("DCI %q was ordered but no UID returned. Do not order it again — %s", name, dciListHint)
	output.PrintError("%v", noColor, err)
	return err
}

// dciRequestMayHaveWorked says if the API can have done what a failed call
// asked, such as an order or a cancellation. Only an error that proves the API
// did not act returns false: an API refusal (a status below 500), or a request
// that did not leave the client. A server error, a response that the SDK cannot
// read, a timeout, and a connection that broke after the request was sent do
// not prove it.
func dciRequestMayHaveWorked(err error) bool {
	if apiErr, ok := errors.AsType[*megaport.ErrorResponse](err); ok {
		return apiErr.Response != nil && apiErr.Response.StatusCode >= http.StatusInternalServerError
	}
	if errors.Is(err, megaport.ErrBuyDCIRequestNil) || errors.Is(err, megaport.ErrCancelSolutionRequestNil) ||
		errors.Is(err, megaport.ErrSolutionUIDRequired) || errors.Is(err, syscall.ECONNREFUSED) {
		return false
	}
	var dnsErr *net.DNSError
	return !errors.As(err, &dnsErr)
}

// dciResultUnknown wraps err from a call that possibly worked. It tells the user
// to run the command again, because a second run says if the DCI is already in
// the state. state is the DCI state after the command, such as "locked".
func dciResultUnknown(command, uid, state string, err error) error {
	return fmt.Errorf("the result is not known, and the DCI is possibly %s. Run 'megaport-cli dci %s %s' again. If the DCI is %s, the command tells you: %w", state, command, uid, state, err)
}

// dciOrderResultUnknown reports an order call that failed in a way that does
// not show if the API accepted the order. The message tells the user to check
// before a second order, because an accepted order is billed.
func dciOrderResultUnknown(name string, err error, noColor bool) error {
	err = fmt.Errorf("the result of the order for DCI %q is not known: %w. The order is possibly placed. Do not order it again before you check — %s", name, err, dciListHint)
	output.PrintError("%v", noColor, err)
	return err
}

// dciWaitError reports a wait for provisioning that did not end with a
// provisioned DCI. The order is already placed, so the message says so. A wait
// that ran out of time is not a failed DCI: the DCI continues to provision.
func dciWaitError(uid string, err error, noColor bool) error {
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("DCI %s was ordered and is still provisioning. Do not order it again — run 'megaport-cli dci status %s' to check it: %w", uid, uid, err)
	} else {
		err = fmt.Errorf("DCI %s was ordered, but the wait for provisioning failed: %w", uid, err)
	}
	output.PrintError("%v", noColor, err)
	return err
}

// waitForDCIProvision polls the DCI's status until it is provisioned. With
// capWait, DefaultProvisionTimeout bounds the wait. Without it, only the
// deadline of ctx bounds the wait, which is the --timeout of the user. The API
// rolls the status up from the members, so the DCI is ready only when both
// Ports and the VXC are ready. It runs after the order is placed, so it must
// never be wrapped in an order-submission retry. A status read changes
// nothing, so each read uses the retry for idempotent calls, which obeys
// --no-retry and --max-retries.
func waitForDCIProvision(ctx context.Context, client *megaport.Client, name, uid string, capWait bool) error {
	if capWait {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, utils.DefaultProvisionTimeout)
		defer cancel()
	}
	return utils.WaitForProvision(ctx, "DCI", name, uid, func(ctx context.Context) (string, error) {
		var dci *megaport.Solution
		if err := utils.WithIdempotentRetry(ctx, func(ctx context.Context) error {
			var e error
			dci, e = client.SolutionService.GetSolution(ctx, uid)
			return e
		}); err != nil {
			return "", err
		}
		if dci == nil {
			return "", fmt.Errorf("DCI %s not found while waiting for provisioning", uid)
		}
		return dci.ProvisioningStatus, nil
	})
}

// dciEnd is one end of a DCI order, with what the API says about its location.
type dciEnd struct {
	label      string // "A-End" or "B-End"
	locationID int
	zone       string // the diversity zone of the Port, or empty for Megaport to select
	name       string // the name of the location
	speeds     []int  // the Port speeds the end can use, in ascending order
}

// zoneLabel says which diversity zone the Port of the end goes in, for the
// confirmation. An empty zone lets Megaport select the diversity zone.
func (e dciEnd) zoneLabel() string {
	if e.zone == "" {
		return "Selected by Megaport"
	}
	return e.zone
}

// location names the location of the end, such as "123 (Equinix SY1)".
func (e dciEnd) location() string {
	return fmt.Sprintf("%d (%s)", e.locationID, e.name)
}

// offered says which Port speeds the end offers, for an error.
func (e dciEnd) offered() string {
	where := "The location"
	if e.zone != "" {
		where = fmt.Sprintf("The %s diversity zone", e.zone)
	}
	if len(e.speeds) == 0 {
		return where + " offers no Ports"
	}
	return fmt.Sprintf("%s offers %s Mbps", where, validation.FormatIntSlice(e.speeds))
}

// dciEndPortSpeeds returns the Port speeds an end of a DCI can use, in
// ascending order. With a diversity zone, the API orders the Port in that zone
// and checks the speed against that zone only, so this does the same. With no
// zone, each speed of the location counts, and Megaport selects a zone that
// offers the Port speed. The second result is false when the location does not
// have the zone.
func dciEndPortSpeeds(location *megaport.LocationV3, zone string) ([]int, bool) {
	var speeds []int
	if zone == "" {
		// GetMegaportSpeeds returns a new slice, so the sort does not change the location.
		speeds = location.GetMegaportSpeeds()
	} else {
		var capacity *megaport.LocationV3DiversityZone
		if location.DiversityZones != nil {
			switch zone {
			case validation.DiversityZoneRed:
				capacity = location.DiversityZones.Red
			case validation.DiversityZoneBlue:
				capacity = location.DiversityZones.Blue
			}
		}
		if capacity == nil {
			return nil, false
		}
		speeds = slices.Clone(capacity.MegaportSpeedMbps)
	}
	slices.Sort(speeds)
	return speeds, true
}

// selectDCIPortSpeed reads the locations of a DCI order and returns both ends
// and the speed of their Ports: the smallest Port speed that can carry the DCI
// speed (req.RateLimit) and that both ends offer. Both Ports of a DCI have the
// same speed. An end with a diversity zone offers only the Port speeds of that
// zone. An end with no diversity zone offers the Port speeds of each zone of
// its location, and Megaport selects the zone. It refuses the order when the
// ends cannot carry the speed.
func selectDCIPortSpeed(ctx context.Context, client *megaport.Client, req *megaport.BuyDCIRequest) ([2]dciEnd, int, error) {
	ends := [2]dciEnd{
		{label: "A-End", locationID: req.AEndLocationID, zone: req.AEndDiversityZone},
		{label: "B-End", locationID: req.BEndLocationID, zone: req.BEndDiversityZone},
	}

	// newDCIRequest validates the speed, so the table has an entry for it.
	carriers := validation.DCIPortSpeeds[req.RateLimit]

	// One read of the location list gives both locations. The SDK has no read
	// of one location: GetLocationByIDV3 also reads the full list.
	locations, err := client.LocationService.ListLocationsV3(ctx)
	if err != nil {
		// A failed read, a 404 included, is not a mistake in the input. The list
		// has no ID in its path, so a 404 means a wrong endpoint or environment.
		return ends, 0, fmt.Errorf("failed to read the locations: %w", err)
	}

	for i := range ends {
		end := &ends[i]
		idx := slices.IndexFunc(locations, func(l *megaport.LocationV3) bool {
			return l != nil && l.ID == end.locationID
		})
		if idx < 0 {
			// A location ID that does not exist is a mistake in the input.
			return ends, 0, exitcodes.NewUsageError(fmt.Errorf("no %s location found with ID: %d", end.label, end.locationID))
		}
		location := locations[idx]
		end.name = location.Name

		speeds, hasZone := dciEndPortSpeeds(location, end.zone)
		if !hasZone {
			return ends, 0, exitcodes.NewUsageError(fmt.Errorf("%s location %s does not have a %s diversity zone",
				end.label, end.location(), end.zone))
		}
		end.speeds = speeds

		if !slices.ContainsFunc(carriers, func(c int) bool { return slices.Contains(speeds, c) }) {
			zone := ""
			if end.zone != "" {
				zone = fmt.Sprintf(" in the %s diversity zone", end.zone)
			}
			return ends, 0, exitcodes.NewUsageError(fmt.Errorf("%s location %s does not offer a Port for a %d Mbps DCI%s, which needs a %s Mbps Port. %s",
				end.label, end.location(), req.RateLimit, zone, validation.FormatIntSlice(carriers), end.offered()))
		}
	}

	// The table lists the Port speeds smallest first, so the first match is the smallest.
	for _, carrier := range carriers {
		if slices.Contains(ends[0].speeds, carrier) && slices.Contains(ends[1].speeds, carrier) {
			return ends, carrier, nil
		}
	}
	// Each end offers a Port that can carry the speed, but not the same one.
	return ends, 0, exitcodes.NewUsageError(fmt.Errorf("locations %s and %s do not offer the same Port speed for a %d Mbps DCI, which needs a %s Mbps Port at both ends. A-End: %s. B-End: %s",
		ends[0].location(), ends[1].location(), req.RateLimit, validation.FormatIntSlice(carriers),
		ends[0].offered(), ends[1].offered()))
}

func ListDCIs(cmd *cobra.Command, _ []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)
	ctx, cancel, client, err := clients.Login(cmd)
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

	ctx, cancel, client, err := clients.Login(cmd)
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

	ctx, cancel, client, err := clients.Login(cmd)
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

// showUpdatedDCI reads the DCI again after a change and shows what changed. The
// change is already made when this runs, so a failed read is not an error.
func showUpdatedDCI(ctx context.Context, client *megaport.Client, original *megaport.Solution, noColor bool) {
	getSpinner := output.PrintResourceGetting("DCI", original.UID, noColor)

	updated, err := getDCI(ctx, client, original.UID)

	getSpinner.Stop()

	if err != nil {
		output.PrintWarning("The DCI was changed, but the CLI failed to get its new details: %v", noColor, err)
		return
	}

	displayDCIChanges(original, updated, noColor)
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

// readDCIForChange reads the DCI that a command changes, with a spinner. On a
// failed read, it prints the error and returns it for the caller to return.
func readDCIForChange(ctx context.Context, client *megaport.Client, uid string, noColor bool) (*megaport.Solution, error) {
	getSpinner := output.PrintResourceGetting("DCI", uid, noColor)

	dci, err := getDCI(ctx, client, uid)

	getSpinner.Stop()

	if err != nil {
		return nil, dciError("get DCI", uid, err, noColor)
	}
	return dci, nil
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
	return dciErrorHasStatus(err, http.StatusNotFound)
}

// dciErrorHasStatus reports if err is an API error with the given HTTP status.
func dciErrorHasStatus(err error, status int) bool {
	var apiErr *megaport.ErrorResponse
	return errors.As(err, &apiErr) && apiErr.Response != nil && apiErr.Response.StatusCode == status
}

// dciError reports a failed action on one DCI, such as "get DCI". It adds a
// hint to the error, prints the error, and returns it for the caller to return.
func dciError(action, uid string, err error, noColor bool) error {
	err = wrapDCIError(uid, err)
	output.PrintError("Failed to %s: %v", noColor, action, err)
	return fmt.Errorf("failed to %s: %w", action, err)
}
