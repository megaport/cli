package dci

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
)

// buyDCIJSON is the JSON input of `dci buy`. megaport.BuyDCIRequest has no JSON
// tags, because the SDK builds the order from it instead of sending it. The
// speed of the DCI goes to BuyDCIRequest.RateLimit. The command sets
// BuyDCIRequest.PortSpeed later, from the Port speeds of both locations.
type buyDCIJSON struct {
	Name                  string `json:"name"`
	AEndLocationID        int    `json:"aEndLocationId"`
	BEndLocationID        int    `json:"bEndLocationId"`
	Speed                 int    `json:"speed"`
	Term                  int    `json:"term"`
	AutoRenewTerm         bool   `json:"autoRenewTerm"`
	ServiceLevelReference string `json:"serviceLevelReference"`
	AEndDiversityZone     string `json:"aEndDiversityZone"`
	BEndDiversityZone     string `json:"bEndDiversityZone"`
}

// updateDCIJSON is the JSON input of `dci update`. A nil field is left as it is.
type updateDCIJSON struct {
	Name                  *string `json:"name"`
	ServiceLevelReference *string `json:"serviceLevelReference"`
}

// dciUpdate holds the fields `dci update` changes. A nil field is left as it is.
// The API sets both fields on every update, so the command fills a nil field
// with the DCI's current value before it sends the request.
type dciUpdate struct {
	Name                  *string
	ServiceLevelReference *string
}

// errNoDCIUpdateField is the error for a `dci update` that changes no field.
var errNoDCIUpdateField = errors.New("at least one field must be updated")

func (u *dciUpdate) validate() error {
	if u.Name == nil && u.ServiceLevelReference == nil {
		return exitcodes.NewUsageError(errNoDCIUpdateField)
	}
	if u.Name != nil {
		if err := validation.ValidateDCIName(*u.Name); err != nil {
			return err
		}
	}
	if u.ServiceLevelReference != nil {
		return validation.ValidateDCIServiceLevelReference(*u.ServiceLevelReference)
	}
	return nil
}

// decodeStrictJSON rejects an unknown field, so a misspelled field fails
// instead of being dropped from an order or an update. It also rejects content after the
// first JSON value, such as a second object.
func decodeStrictJSON(data []byte, v interface{}) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("failed to parse JSON: unexpected content after the JSON object")
	}
	return nil
}

// newDCIRequest builds and validates the order from the input of one input
// mode. All three input modes use it, so the same input gives the same order.
// It trims the text fields and changes the diversity zones to lowercase.
func newDCIRequest(in buyDCIJSON) (*megaport.BuyDCIRequest, error) {
	req := &megaport.BuyDCIRequest{
		Name:                  strings.TrimSpace(in.Name),
		AEndLocationID:        in.AEndLocationID,
		BEndLocationID:        in.BEndLocationID,
		RateLimit:             in.Speed,
		Term:                  in.Term,
		AutoRenewTerm:         in.AutoRenewTerm,
		ServiceLevelReference: strings.TrimSpace(in.ServiceLevelReference),
		AEndDiversityZone:     validation.NormalizeDiversityZone(in.AEndDiversityZone),
		BEndDiversityZone:     validation.NormalizeDiversityZone(in.BEndDiversityZone),
	}
	if err := validation.ValidateDCIRequest(req); err != nil {
		return nil, err
	}
	return req, nil
}

func processJSONDCIInput(jsonStr, jsonFile string) (*megaport.BuyDCIRequest, error) {
	jsonData, err := utils.ReadJSONInput(jsonStr, jsonFile)
	if err != nil {
		return nil, exitcodes.NewUsageError(err)
	}

	in := buyDCIJSON{}
	if err := decodeStrictJSON(jsonData, &in); err != nil {
		return nil, exitcodes.NewUsageError(err)
	}

	return newDCIRequest(in)
}

func processFlagDCIInput(cmd *cobra.Command) (*megaport.BuyDCIRequest, error) {
	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	name, _ := cmd.Flags().GetString("name")
	aEndLocationID, _ := cmd.Flags().GetInt("a-end-location-id")
	bEndLocationID, _ := cmd.Flags().GetInt("b-end-location-id")
	speed, _ := cmd.Flags().GetInt("speed")
	term, _ := cmd.Flags().GetInt("term")
	autoRenew, _ := cmd.Flags().GetBool("auto-renew")
	serviceLevelReference, _ := cmd.Flags().GetString("service-level-reference")
	aEndDiversityZone, _ := cmd.Flags().GetString("a-end-diversity-zone")
	bEndDiversityZone, _ := cmd.Flags().GetString("b-end-diversity-zone")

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

func processJSONUpdateDCIInput(jsonStr, jsonFile string) (*dciUpdate, error) {
	jsonData, err := utils.ReadJSONInput(jsonStr, jsonFile)
	if err != nil {
		return nil, exitcodes.NewUsageError(err)
	}

	in := updateDCIJSON{}
	if err := decodeStrictJSON(jsonData, &in); err != nil {
		return nil, exitcodes.NewUsageError(err)
	}

	update := &dciUpdate{Name: in.Name, ServiceLevelReference: in.ServiceLevelReference}
	if err := update.validate(); err != nil {
		return nil, err
	}
	return update, nil
}

func processFlagUpdateDCIInput(cmd *cobra.Command) (*dciUpdate, error) {
	update := &dciUpdate{}
	// Flag read errors are intentionally ignored — flags are registered by the command builder.
	if cmd.Flags().Changed(nameFlagName) {
		name, _ := cmd.Flags().GetString(nameFlagName)
		update.Name = &name
	}
	// An explicit empty value clears the reference.
	if cmd.Flags().Changed(serviceLevelReferenceFlagName) {
		reference, _ := cmd.Flags().GetString(serviceLevelReferenceFlagName)
		update.ServiceLevelReference = &reference
	}
	if err := update.validate(); err != nil {
		return nil, err
	}
	return update, nil
}
