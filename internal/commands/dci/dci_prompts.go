package dci

import (
	"fmt"
	"strings"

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
		return 0, fmt.Errorf("%s is required", field)
	}
	return validation.ParseInt(field, strings.TrimSpace(answer))
}

func promptForDCIDetails(noColor bool) (*megaport.BuyDCIRequest, error) {
	name, err := utils.ResourcePrompt("dci", "Enter DCI name (required): ", noColor)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("DCI name is required")
	}

	aEndLocationID, err := promptRequiredInt("Enter A-End location ID (required): ", "A-End location ID", noColor)
	if err != nil {
		return nil, err
	}

	bEndLocationID, err := promptRequiredInt("Enter B-End location ID (required): ", "B-End location ID", noColor)
	if err != nil {
		return nil, err
	}

	speed, err := promptRequiredInt(fmt.Sprintf("Enter speed in Mbps (%s) (required): ", validation.FormatIntSlice(validation.ValidDCISpeeds)), "speed", noColor)
	if err != nil {
		return nil, err
	}

	term, err := promptRequiredInt(
		fmt.Sprintf("Enter term (%s months) (required): ", validation.FormatIntSlice(validation.ValidDCIContractTerms)),
		"term", noColor)
	if err != nil {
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
			return nil, err
		}
	}

	serviceLevelReference, err := utils.ResourcePrompt("dci", "Enter service level reference (optional): ", noColor)
	if err != nil {
		return nil, err
	}

	aEndDiversityZone, err := utils.ResourcePrompt("dci", fmt.Sprintf("Enter %s diversity zone (%s, leave empty to let Megaport select): ", "A-End", strings.Join(validation.ValidDiversityZones, "/")), noColor)
	if err != nil {
		return nil, err
	}

	bEndDiversityZone, err := utils.ResourcePrompt("dci", fmt.Sprintf("Enter %s diversity zone (%s, leave empty to let Megaport select): ", "B-End", strings.Join(validation.ValidDiversityZones, "/")), noColor)
	if err != nil {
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
