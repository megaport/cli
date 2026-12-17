package cmdbuilder

import (
	"fmt"
	"strings"

	"github.com/megaport/megaport-cli/internal/validation"
)

// WithDCICreationFlags adds the flags for buying a DCI without marking them required
func (b *CommandBuilder) WithDCICreationFlags() *CommandBuilder {
	zones := strings.Join(validation.ValidDiversityZones, ", ")
	b.WithFlag("name", "", "DCI name")
	b.WithIntFlag("a-end-location-id", 0, "Location ID of the A-End Port")
	b.WithIntFlag("b-end-location-id", 0, "Location ID of the B-End Port")
	b.WithIntFlag("speed", 0, fmt.Sprintf("Speed of the DCI in Mbps (%s)", validation.FormatIntSlice(validation.ValidDCISpeeds)))
	b.WithIntFlag("term", 0, fmt.Sprintf("Contract term in months (%s)", validation.FormatIntSlice(validation.ValidDCIContractTerms)))
	b.WithBoolFlag("auto-renew", false, "Whether to automatically renew the contract term")
	b.WithFlag("service-level-reference", "", "A service level reference for the DCI")
	b.WithFlag("a-end-diversity-zone", "", fmt.Sprintf("Diversity zone for the A-End Port (%s). If you omit it, Megaport selects the diversity zone", zones))
	b.WithFlag("b-end-diversity-zone", "", fmt.Sprintf("Diversity zone for the B-End Port (%s). If you omit it, Megaport selects the diversity zone", zones))
	return b
}

// WithDCIUpdateFlags adds the flags for updating a DCI
func (b *CommandBuilder) WithDCIUpdateFlags() *CommandBuilder {
	b.WithFlag("name", "", "New DCI name")
	b.WithFlag("service-level-reference", "", "New service level reference (an empty value clears it)")
	return b
}
