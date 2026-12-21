package dci

import (
	"fmt"
	"strings"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
)

func promptRequiredInt(msg, field string, noColor bool) (int, error) {
	answer, err := utils.ResourcePrompt("dci", msg, noColor)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(answer) == "" {
		return 0, exitcodes.NewUsageError(fmt.Errorf("%s is required", field))
	}
	n, err := validation.ParseInt(field, strings.TrimSpace(answer))
	if err != nil {
		return 0, exitcodes.NewUsageError(err)
	}
	return n, nil
}

// An answer that the command refuses is a mistake in the input, so each such
// error has the usage exit code, as it has with flags and with JSON.
//
// promptForDCIDetails asks for each field of a DCI order. It validates each
// answer immediately after its prompt, so a bad answer stops the session
// before the user answers the remaining prompts.
func promptForDCIDetails(noColor bool) (*megaport.BuyDCIRequest, error) {
	name, err := utils.ResourcePrompt("dci", "Enter DCI name (required): ", noColor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, exitcodes.NewUsageError(fmt.Errorf("DCI name is required"))
	}

	aEndLocationID, err := promptRequiredInt("Enter A-End location ID (required): ", "A-End location ID", noColor)
	if err != nil {
		return nil, err
	}

	if aEndLocationID <= 0 {
		return nil, validation.NewValidationError("A-End location ID", aEndLocationID, "must be a positive integer")
	}

	bEndLocationID, err := promptRequiredInt("Enter B-End location ID (required): ", "B-End location ID", noColor)
	if err != nil {
		return nil, err
	}
	if bEndLocationID <= 0 {
		return nil, validation.NewValidationError("B-End location ID", bEndLocationID, "must be a positive integer")
	}
	if bEndLocationID == aEndLocationID {
		return nil, validation.NewValidationError("B-End location ID", bEndLocationID, "must be different from the A-End location ID")
	}

	speed, err := promptRequiredInt(fmt.Sprintf("Enter speed in Mbps (%s) (required): ", validation.FormatIntSlice(validation.ValidDCISpeeds)), "speed", noColor)
	if err != nil {
		return nil, err
	}
	if err := validation.ValidateDCISpeed(speed); err != nil {
		return nil, err
	}

	term, err := promptRequiredInt(
		fmt.Sprintf("Enter term (%s months) (required): ", validation.FormatIntSlice(validation.ValidDCIContractTerms)),
		"term", noColor)
	if err != nil {
		return nil, err
	}
	if err := validation.ValidateDCIContractTerm(term); err != nil {
		return nil, err
	}

	autoRenew := false
	autoRenewStr, err := utils.ResourcePrompt("dci", "Auto-renew (y/yes/n/no, leave empty for no): ", noColor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(autoRenewStr) != "" {
		autoRenew, err = utils.ParseYesNo(autoRenewStr)
		if err != nil {
			return nil, exitcodes.NewUsageError(err)
		}
	}

	serviceLevelReference, err := utils.ResourcePrompt("dci", "Enter service level reference (optional): ", noColor)
	if err != nil {
		return nil, err
	}
	if err := validation.ValidateDCIServiceLevelReference(strings.TrimSpace(serviceLevelReference)); err != nil {
		return nil, err
	}

	aEndDiversityZone, err := utils.ResourcePrompt("dci", fmt.Sprintf("Enter %s diversity zone (%s, leave empty to let Megaport select): ", "A-End", strings.Join(validation.ValidDiversityZones, "/")), noColor)
	if err != nil {
		return nil, err
	}
	if err := validation.ValidateDiversityZone("A-End diversity zone", validation.NormalizeDiversityZone(aEndDiversityZone)); err != nil {
		return nil, err
	}

	bEndDiversityZone, err := utils.ResourcePrompt("dci", fmt.Sprintf("Enter %s diversity zone (%s, leave empty to let Megaport select): ", "B-End", strings.Join(validation.ValidDiversityZones, "/")), noColor)
	if err != nil {
		return nil, err
	}
	if err := validation.ValidateDiversityZone("B-End diversity zone", validation.NormalizeDiversityZone(bEndDiversityZone)); err != nil {
		return nil, err
	}

	return newDCIRequest(buyDCIJSON{
		Name:                  name,
		AEndLocationID:        aEndLocationID,
		BEndLocationID:        bEndLocationID,
		Speed:                 speed,
		Term:                  term,
		AutoRenewTerm:         autoRenew,
		ServiceLevelReference: serviceLevelReference,
		AEndDiversityZone:     aEndDiversityZone,
		BEndDiversityZone:     bEndDiversityZone,
	})
}

// promptForUpdateDCIDetails asks for the fields to change. An empty answer
// leaves a field as it is, so the prompts cannot clear the service level
// reference: use --service-level-reference "" for that.
func promptForUpdateDCIDetails(noColor bool) (*dciUpdate, error) {
	// An empty answer skips the field, so a nil pointer goes to newDCIUpdate.
	var name, reference *string

	nameAnswer, err := utils.ResourcePrompt("dci", "Enter new DCI name (leave empty to skip): ", noColor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(nameAnswer) != "" {
		name = &nameAnswer
	}

	referenceAnswer, err := utils.ResourcePrompt("dci", "Enter new service level reference (leave empty to skip): ", noColor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(referenceAnswer) != "" {
		reference = &referenceAnswer
	}

	return newDCIUpdate(name, reference)
}
