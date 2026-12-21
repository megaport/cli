package validation

import (
	"slices"
	"strings"
	"testing"

	megaport "github.com/megaport/megaportgo"
	"github.com/stretchr/testify/assert"
)

func validDCIRequest() *megaport.BuyDCIRequest {
	return &megaport.BuyDCIRequest{
		Name:           "My DCI",
		AEndLocationID: 123,
		BEndLocationID: 456,
		RateLimit:      10000,
		Term:           12,
	}
}

func TestValidateDCIContractTerm(t *testing.T) {
	for _, term := range ValidDCIContractTerms {
		assert.NoError(t, ValidateDCIContractTerm(term), "term %d", term)
	}
	// A DCI does not accept the month-to-month term that a Port accepts.
	for _, term := range []int{0, 1, 6, 72, -12} {
		err := ValidateDCIContractTerm(term)
		assert.Error(t, err, "term %d", term)
	}
	assert.Equal(t, []int{12, 24, 36, 48, 60}, ValidDCIContractTerms)
}

func TestValidateDCIName(t *testing.T) {
	assert.NoError(t, ValidateDCIName("My DCI"))
	assert.Error(t, ValidateDCIName(""))
	assert.Error(t, ValidateDCIName("   "))
}

func TestValidateDCIServiceLevelReference(t *testing.T) {
	assert.NoError(t, ValidateDCIServiceLevelReference(""))
	assert.NoError(t, ValidateDCIServiceLevelReference(strings.Repeat("x", MaxDCIServiceLevelReferenceLength)))
	assert.Error(t, ValidateDCIServiceLevelReference(strings.Repeat("x", MaxDCIServiceLevelReferenceLength+1)))
	// The limit counts characters, not bytes. "é" is two bytes in UTF-8.
	assert.NoError(t, ValidateDCIServiceLevelReference(strings.Repeat("é", MaxDCIServiceLevelReferenceLength)))
	assert.Error(t, ValidateDCIServiceLevelReference(strings.Repeat("é", MaxDCIServiceLevelReferenceLength+1)))
}

func TestValidateDCIRequest(t *testing.T) {
	tests := []struct {
		name     string
		modify   func(*megaport.BuyDCIRequest)
		expected string
	}{
		{name: "valid", modify: func(r *megaport.BuyDCIRequest) {}},
		{name: "same location at both ends", modify: func(r *megaport.BuyDCIRequest) { r.BEndLocationID = r.AEndLocationID }, expected: "must be different from the A-End location ID"},
		{name: "empty name", modify: func(r *megaport.BuyDCIRequest) { r.Name = " " }, expected: "DCI name"},
		{name: "no A-End location", modify: func(r *megaport.BuyDCIRequest) { r.AEndLocationID = 0 }, expected: "A-End location ID"},
		{name: "negative B-End location", modify: func(r *megaport.BuyDCIRequest) { r.BEndLocationID = -1 }, expected: "B-End location ID"},
		{name: "no speed", modify: func(r *megaport.BuyDCIRequest) { r.RateLimit = 0 }, expected: "speed"},
		{name: "speed a DCI is not sold at", modify: func(r *megaport.BuyDCIRequest) { r.RateLimit = 40000 }, expected: "must be one of: [1000 10000 25000 50000 100000 400000]"},
		{name: "invalid term", modify: func(r *megaport.BuyDCIRequest) { r.Term = 1 }, expected: "contract term"},
		{name: "reference too long", modify: func(r *megaport.BuyDCIRequest) {
			r.ServiceLevelReference = strings.Repeat("x", MaxDCIServiceLevelReferenceLength+1)
		}, expected: "service level reference"},
		{name: "both diversity zones", modify: func(r *megaport.BuyDCIRequest) { r.AEndDiversityZone, r.BEndDiversityZone = "red", "blue" }},
		{name: "unknown A-End diversity zone", modify: func(r *megaport.BuyDCIRequest) { r.AEndDiversityZone = "gren" }, expected: "A-End diversity zone"},
		{name: "unknown B-End diversity zone", modify: func(r *megaport.BuyDCIRequest) { r.BEndDiversityZone = "auto" }, expected: "B-End diversity zone"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validDCIRequest()
			tt.modify(req)

			err := ValidateDCIRequest(req)
			if tt.expected == "" {
				assert.NoError(t, err)
				return
			}
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tt.expected)
			}
		})
	}
}

func TestValidateDiversityZone(t *testing.T) {
	for _, zone := range []string{"", "red", "blue"} {
		assert.NoError(t, ValidateDiversityZone("diversity zone", zone), "zone %q", zone)
	}
	// The API reads these as "no zone" and does not refuse them, so the CLI must.
	for _, zone := range []string{"gren", "none", "null", "auto", "Red", " red"} {
		err := ValidateDiversityZone("diversity zone", zone)
		if assert.Error(t, err, "zone %q", zone) {
			assert.Contains(t, err.Error(), "must be one of: red, blue")
		}
	}
}

func TestNormalizeDiversityZone(t *testing.T) {
	assert.Equal(t, "red", NormalizeDiversityZone(" Red "))
	assert.Equal(t, "blue", NormalizeDiversityZone("BLUE"))
	assert.Empty(t, NormalizeDiversityZone("  "))
}

// Each DCI speed has Port speeds that can carry it, and the table has no other speed.
func TestDCIPortSpeeds(t *testing.T) {
	// ValidDCISpeeds comes from the table. This list is the copy that fails
	// the test when a speed is added to, or removed from, the table.
	assert.Equal(t, []int{1000, 10000, 25000, 50000, 100000, 400000}, ValidDCISpeeds)
	for _, speed := range ValidDCISpeeds {
		carriers := DCIPortSpeeds[speed]
		assert.NotEmpty(t, carriers, "speed %d", speed)
		// The Port speed selection takes the first match, so the order is part of the table.
		assert.True(t, slices.IsSorted(carriers), "the Port speeds of speed %d must be smallest first", speed)
		for _, carrier := range carriers {
			assert.GreaterOrEqual(t, carrier, speed, "a Port must be at least as fast as the DCI")
		}
	}
}

func TestValidateDCICancellation(t *testing.T) {
	tests := []struct {
		name     string
		reason   string
		comment  string
		expected string
	}{
		{name: "no reason and no comment"},
		{name: "comment without a reason is left to the API", comment: "No longer needed"},
		{name: "reason with a comment", reason: megaport.SolutionCancellationReasonProjectEnded, comment: "Migration complete"},
		{name: "internal reason is refused", reason: megaport.SolutionCancellationReasonBillingIssues, expected: "cancellation reason"},
		{name: "reason without a comment", reason: megaport.SolutionCancellationReasonOther, expected: "is required with the reason OTHER"},
		{name: "reason with a blank comment", reason: megaport.SolutionCancellationReasonPricing, comment: "  ", expected: "is required with the reason PRICING"},
		{name: "unknown reason", reason: "BORED", comment: "x", expected: "cancellation reason"},
		{name: "reason in lower case", reason: "other", comment: "x", expected: "cancellation reason"},
		{name: "comment too long", comment: strings.Repeat("x", MaxDCICancellationCommentLength+1), expected: "cannot exceed 400 characters"},
		{name: "comment at the limit", reason: megaport.SolutionCancellationReasonOther, comment: strings.Repeat("x", MaxDCICancellationCommentLength)},
		{name: "comment at the limit in multi-byte characters", reason: megaport.SolutionCancellationReasonOther, comment: strings.Repeat("é", MaxDCICancellationCommentLength)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateDCICancellation(tt.reason, tt.comment)
			if tt.expected == "" {
				assert.NoError(t, err)
				return
			}
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tt.expected)
			}
		})
	}
}

// TestValidDCICancellationReasons fails if a reason is added to the list, or
// removed from it. The list is the nine reasons that the Megaport Portal
// offers. BILLING_ISSUES is left out on purpose.
func TestValidDCICancellationReasons(t *testing.T) {
	assert.Equal(t, []string{
		"MOVED_TO_CLOUD_NATIVE_SOL",
		"OTHER",
		"PRICING",
		"PRODUCT_PERFORMANCE",
		"PROJECT_ENDED",
		"PROOF_OF_CONCEPT",
		"SERVICE_MOVED",
		"SERVICE_ORDERED_IN_ERROR",
		"SWITCHING_PROVIDER",
	}, ValidDCICancellationReasons)
	assert.NotContains(t, ValidDCICancellationReasons, megaport.SolutionCancellationReasonBillingIssues)

	for _, reason := range ValidDCICancellationReasons {
		assert.NoError(t, ValidateDCICancellation(reason, "comment"), reason)
	}
}
