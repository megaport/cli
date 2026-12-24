package dci

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/megaport/megaport-cli/internal/base/output"
	megaport "github.com/megaport/megaportgo"
)

// dciListOutput is a DCI as `dci list` shows it. Term is nil when the API
// sends no term, so JSON shows null, as it does for `dci get`.
type dciListOutput struct {
	output.Output         `json:"-" header:"-"`
	UID                   string `json:"uid" header:"UID"`
	Name                  string `json:"name" header:"Name"`
	Term                  *int   `json:"term" header:"Term"`
	Active                bool   `json:"active" header:"Active"`
	Locked                bool   `json:"locked" header:"Locked"`
	ServiceLevelReference string `json:"service_level_reference" header:"Service Level Reference"`
}

func printDCIList(dcis []*megaport.SolutionSummary, format string, noColor bool) error {
	outputs := make([]dciListOutput, 0, len(dcis))
	for _, d := range dcis {
		if d == nil {
			return fmt.Errorf("invalid DCI: nil value")
		}
		outputs = append(outputs, dciListOutput{
			UID:                   d.UID,
			Name:                  d.Name,
			Term:                  nilIfZero(d.ContractTermMonths),
			Active:                d.Active,
			Locked:                d.Locked,
			ServiceLevelReference: d.ServiceLevelReference,
		})
	}
	return output.PrintOutput(outputs, format, noColor)
}

// nilIfZero returns nil for 0. The SDK sets 0 when the API sends null, and 0 is
// not a valid term, speed, or location ID. With nil, JSON shows null, so a
// script does not read a speed or a term of 0.
func nilIfZero(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// dciOutput is one DCI with its term, price and member services, as `dci get`
// shows it. The table leaves out the fields marked header:"-". A field is nil
// when the API does not send it, so JSON shows null and a script cannot read
// it as "no term", "no renewal", or a rate of 0. Speed and the location IDs
// are null until Megaport creates the VXC of the DCI.
type dciOutput struct {
	output.Output         `json:"-" header:"-"`
	UID                   string       `json:"uid" header:"UID"`
	Name                  string       `json:"name" header:"Name"`
	ProvisioningStatus    string       `json:"provisioning_status" header:"Status"`
	Speed                 *int         `json:"speed" header:"Speed"`
	ALocationID           *int         `json:"a_end_location_id" header:"-"`
	BLocationID           *int         `json:"b_end_location_id" header:"-"`
	Term                  *int         `json:"term" header:"Term"`
	AutoRenew             *bool        `json:"auto_renew" header:"-"`
	MonthlyRate           *json.Number `json:"monthly_rate" header:"Monthly Rate"`
	Currency              *string      `json:"currency" header:"Currency"`
	Locked                bool         `json:"locked" header:"Locked"`
	Active                bool         `json:"active" header:"-"`
	ServiceLevelReference string       `json:"service_level_reference" header:"-"`
	AEndPortUID           string       `json:"a_end_port_uid" header:"A-End Port UID"`
	BEndPortUID           string       `json:"b_end_port_uid" header:"B-End Port UID"`
	VXCUID                string       `json:"vxc_uid" header:"VXC UID"`
}

// toDCIOutput builds the output of one DCI. billable may be nil, which leaves
// the term, the auto-renew setting and the price empty.
func toDCIOutput(dci *megaport.Solution, billable *megaport.SolutionBillable) (dciOutput, error) {
	if dci == nil {
		return dciOutput{}, fmt.Errorf("invalid DCI: nil value")
	}
	out := dciOutput{
		UID:                   dci.UID,
		Name:                  dci.Name,
		ProvisioningStatus:    dci.ProvisioningStatus,
		Speed:                 nilIfZero(dci.SpeedMbps),
		ALocationID:           nilIfZero(dci.ALocationID),
		BLocationID:           nilIfZero(dci.BLocationID),
		Locked:                dci.Locked,
		Active:                dci.Active,
		ServiceLevelReference: dci.ServiceLevelReference,
		AEndPortUID:           dci.MemberUID(megaport.SolutionMemberRoleAEndPort),
		BEndPortUID:           dci.MemberUID(megaport.SolutionMemberRoleBEndPort),
		VXCUID:                dci.MemberUID(megaport.SolutionMemberRoleVXC),
	}
	if billable != nil {
		out.Term = &billable.ContractTermMonths
		out.AutoRenew = &billable.AutoRenewTerm
		if billable.Price != nil {
			if billable.Price.Currency != "" {
				currency := billable.Price.Currency
				out.Currency = &currency
			}
			// The API sends no rate to a company without pricing visibility.
			// json.Number gives a number in JSON and two decimals in a table.
			if billable.Price.MonthlyRate != nil {
				rate := json.Number(strconv.FormatFloat(*billable.Price.MonthlyRate, 'f', 2, 64))
				out.MonthlyRate = &rate
			}
		}
	}
	return out, nil
}

func printDCI(dci *megaport.Solution, billable *megaport.SolutionBillable, format string, noColor bool) error {
	out, err := toDCIOutput(dci, billable)
	if err != nil {
		return err
	}
	return output.PrintOutput([]dciOutput{out}, format, noColor)
}

// dciStatusOutput is a DCI as `dci status` shows it.
type dciStatusOutput struct {
	output.Output `json:"-" header:"-"`
	UID           string `json:"uid" header:"UID"`
	Name          string `json:"name" header:"Name"`
	Status        string `json:"status" header:"Status"`
	Type          string `json:"type" header:"Type"`
	Speed         *int   `json:"speed" header:"Speed"`
}

func printDCIStatus(dci *megaport.Solution, format string, noColor bool) error {
	if dci == nil {
		return fmt.Errorf("invalid DCI: nil value")
	}
	status := []dciStatusOutput{{
		UID:    dci.UID,
		Name:   dci.Name,
		Status: dci.ProvisioningStatus,
		Type:   dci.Type,
		Speed:  nilIfZero(dci.SpeedMbps),
	}}
	return output.PrintOutput(status, format, noColor)
}

// displayDCIChanges shows the fields of a DCI that a command changed. Neither
// DCI can be nil. Get both from getDCI, which returns an error for a nil DCI.
func displayDCIChanges(original, updated *megaport.Solution, noColor bool) {
	changes := []output.FieldChange{
		{Label: "Name", OldValue: original.Name, NewValue: updated.Name},
		{Label: "Service Level Reference", OldValue: output.FormatOptionalString(original.ServiceLevelReference), NewValue: output.FormatOptionalString(updated.ServiceLevelReference)},
		{Label: "Locked", OldValue: output.FormatBool(original.Locked), NewValue: output.FormatBool(updated.Locked)},
	}

	output.DisplayChanges(changes, noColor)
}

// dciCancellationFee returns the early termination fee of a cancellation as
// text, such as "35984.22 USD". The fee is "" when no fee is due. known is false
// when the API did not send an amount, which it does for a company that cannot
// see pricing while days of the term remain.
func dciCancellationFee(charges *megaport.SolutionCancellationCharges) (fee string, known bool) {
	if charges == nil {
		return "", false
	}
	if charges.Total == nil {
		// With no days left in the term, no fee is due and there is no amount to hide.
		return "", charges.RemainingDays == 0
	}
	if *charges.Total <= 0 {
		return "", true
	}
	return strings.TrimSpace(fmt.Sprintf("%.2f %s", *charges.Total, charges.Currency)), true
}

// dciCancellationFeeDetail returns the line that tells the user the fee and what it covers.
func dciCancellationFeeDetail(charges *megaport.SolutionCancellationCharges, fee string) string {
	detail := fmt.Sprintf("Early termination fee: %s", fee)
	if charges.RemainingDays > 0 {
		detail += fmt.Sprintf(". The term has %d days left", charges.RemainingDays)
		if charges.ContractEndsAt != nil {
			detail += fmt.Sprintf(" and ends on %s", charges.ContractEndsAt.UTC().Format("2006-01-02"))
		}
	}
	return detail
}
