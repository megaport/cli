package managed_account

import (
	"fmt"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/clients"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

func ListManagedAccounts(cmd *cobra.Command, args []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)
	ctx, cancel, client, err := clients.Login(cmd)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}
	defer cancel()

	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	accountName, _ := cmd.Flags().GetString("account-name")
	accountRef, _ := cmd.Flags().GetString("account-ref")

	spinner := output.PrintResourceListing("Managed Account", noColor)

	accounts, err := client.ManagedAccountService.ListManagedAccounts(ctx)

	spinner.Stop()

	if err != nil {
		output.PrintError("Failed to list managed accounts: %v", noColor, err)
		return fmt.Errorf("failed to list managed accounts: %w", err)
	}

	filteredAccounts := filterManagedAccounts(accounts, accountName, accountRef)

	limit, _ := cmd.Flags().GetInt("limit")
	return utils.ApplyLimitAndPrint(filteredAccounts, limit, outputFormat, noColor,
		"No managed accounts found.", printManagedAccounts)
}

func GetManagedAccount(cmd *cobra.Command, args []string, noColor bool, outputFormat string) error {
	output.SetOutputFormat(outputFormat)
	ctx, cancel, client, err := clients.Login(cmd)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}
	defer cancel()

	companyUID := args[0]
	accountName := args[1]

	spinner := output.PrintResourceGetting("Managed Account", accountName, noColor)

	account, err := getManagedAccountFunc(ctx, client, companyUID, accountName)

	spinner.Stop()

	if err != nil {
		output.PrintError("Failed to get managed account: %v", noColor, err)
		return fmt.Errorf("failed to get managed account: %w", err)
	}

	err = printManagedAccounts([]*megaport.ManagedAccount{account}, outputFormat, noColor)
	if err != nil {
		return fmt.Errorf("failed to print managed accounts: %w", err)
	}
	return nil
}

func CreateManagedAccount(cmd *cobra.Command, args []string, noColor bool) error {
	ctx, cancel := utils.ContextFromCmd(cmd)
	defer cancel()

	interactive, _ := cmd.Flags().GetBool("interactive")
	jsonStr, _ := cmd.Flags().GetString("json")
	jsonFile, _ := cmd.Flags().GetString("json-file")

	flagsProvided := cmd.Flags().Changed("account-name") || cmd.Flags().Changed("account-ref")

	if err := utils.CheckInteractiveConflict(interactive, utils.HasConflictingInputFlags(cmd)); err != nil {
		output.PrintError("%v", noColor, err)
		return err
	}

	var req *megaport.ManagedAccountRequest
	var err error

	if jsonStr != "" || jsonFile != "" {
		output.PrintInfo("Using JSON input", noColor)
		req, err = buildManagedAccountRequestFromJSON(jsonStr, jsonFile)
		if err != nil {
			output.PrintError("Failed to process JSON input: %v", noColor, err)
			return err
		}
	} else if flagsProvided {
		output.PrintInfo("Using flag input", noColor)
		req, err = buildManagedAccountRequestFromFlags(cmd)
		if err != nil {
			output.PrintError("Failed to process flag input: %v", noColor, err)
			return err
		}
	} else if interactive {
		req, err = buildManagedAccountRequestFromPrompt(noColor)
		if err != nil {
			return err
		}
	} else {
		output.PrintError("No input provided, use --interactive, --json, or flags to specify managed account details", noColor)
		return fmt.Errorf("no input provided, use --interactive, --json, or flags to specify managed account details")
	}

	client, err := config.Login(ctx)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}

	spinner := output.PrintResourceCreating("Managed Account", req.AccountName, noColor)
	account, err := createManagedAccountFunc(ctx, client, req)
	spinner.Stop()

	if err != nil {
		output.PrintError("Failed to create managed account: %v", noColor, err)
		return err
	}

	if account == nil {
		output.PrintError("Managed account create returned an empty API response", noColor)
		return fmt.Errorf("empty response from API")
	}

	output.PrintResourceCreated("Managed Account", account.CompanyUID, noColor)
	return nil
}

func UpdateManagedAccount(cmd *cobra.Command, args []string, noColor bool) error {
	ctx, cancel := utils.ContextFromCmd(cmd)
	defer cancel()

	companyUID := args[0]

	interactive, _ := cmd.Flags().GetBool("interactive")
	jsonStr, _ := cmd.Flags().GetString("json")
	jsonFile, _ := cmd.Flags().GetString("json-file")

	usingJSON := jsonStr != "" || jsonFile != ""
	flagsProvided := cmd.Flags().Changed("account-name") || cmd.Flags().Changed("account-ref")

	if err := utils.CheckInteractiveConflict(interactive, utils.HasConflictingInputFlags(cmd)); err != nil {
		output.PrintError("%v", noColor, err)
		return err
	}

	if !usingJSON && !flagsProvided && !interactive {
		return fmt.Errorf("at least one field must be updated")
	}

	// Validate the JSON body before any network round-trips so malformed or
	// empty input fails fast rather than being masked by a later "account not
	// found" error.
	var jsonPatch *managedAccountUpdatePatch
	if usingJSON {
		output.PrintInfo("Using JSON input", noColor)
		p, err := parseManagedAccountUpdatePatchJSON(jsonStr, jsonFile)
		if err != nil {
			output.PrintError("Failed to process JSON input: %v", noColor, err)
			return err
		}
		if p.isEmpty() {
			return fmt.Errorf("at least one field must be updated")
		}
		jsonPatch = p
	} else if flagsProvided {
		output.PrintInfo("Using flag input", noColor)
	}

	client, err := config.Login(ctx)
	if err != nil {
		output.PrintError("Failed to log in: %v", noColor, err)
		return err
	}

	// Fetch the current account so unspecified fields are preserved rather than
	// blanked: the SDK request has no omitempty and PUTs every field, so a
	// partial update must be merged onto the current state before it's sent.
	currentAccount, err := getManagedAccountByUID(ctx, client, companyUID)
	if err != nil {
		output.PrintError("Failed to fetch current managed account: %v", noColor, err)
		return err
	}

	var req *megaport.ManagedAccountRequest

	switch {
	case usingJSON:
		req = jsonPatch.applyTo(currentAccount)
	case flagsProvided:
		req, err = buildUpdateManagedAccountRequestFromFlags(cmd, currentAccount)
		if err != nil {
			output.PrintError("Failed to process flag input: %v", noColor, err)
			return err
		}
	case interactive:
		req, err = buildUpdateManagedAccountRequestFromPrompt(noColor, currentAccount)
		if err != nil {
			return err
		}
	}

	updateSpinner := output.PrintResourceUpdating("Managed Account", companyUID, noColor)
	updatedAccount, err := updateManagedAccountFunc(ctx, client, companyUID, req)
	updateSpinner.Stop()

	if err != nil {
		output.PrintError("Failed to update managed account: %v", noColor, err)
		return err
	}

	output.PrintResourceUpdated("Managed Account", companyUID, noColor)

	displayManagedAccountChanges(currentAccount, updatedAccount, noColor)

	return nil
}
