package validation

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	megaport "github.com/megaport/megaportgo"
)

// MaxDCIServiceLevelReferenceLength is the longest service level reference, in characters, the API accepts on a DCI.
const MaxDCIServiceLevelReferenceLength = 255

// MaxDCICancellationCommentLength is the longest cancellation comment, in characters, the API accepts on a DCI.
const MaxDCICancellationCommentLength = 400

// ValidDCICancellationReasons lists the cancellation reasons that a customer can
// give for a DCI. BILLING_ISSUES is not in the list, because the API keeps it
// for internal use.
var ValidDCICancellationReasons = []string{
	megaport.SolutionCancellationReasonMovedToCloudNative,
	megaport.SolutionCancellationReasonOther,
	megaport.SolutionCancellationReasonPricing,
	megaport.SolutionCancellationReasonProductPerformance,
	megaport.SolutionCancellationReasonProjectEnded,
	megaport.SolutionCancellationReasonProofOfConcept,
	megaport.SolutionCancellationReasonServiceMoved,
	megaport.SolutionCancellationReasonServiceOrderedInError,
	megaport.SolutionCancellationReasonSwitchingProvider,
}

// ValidateDCICancellation validates the reason and the comment of a DCI cancellation.
// Both are optional. Every reason requires a comment.
func ValidateDCICancellation(reason, comment string) error {
	if utf8.RuneCountInString(comment) > MaxDCICancellationCommentLength {
		return NewValidationError("cancellation comment", comment,
			fmt.Sprintf("cannot exceed %d characters", MaxDCICancellationCommentLength))
	}
	if reason == "" {
		return nil
	}
	if !slices.Contains(ValidDCICancellationReasons, reason) {
		return NewValidationError("cancellation reason", reason,
			fmt.Sprintf("must be one of: %s", strings.Join(ValidDCICancellationReasons, ", ")))
	}
	if strings.TrimSpace(comment) == "" {
		return NewValidationError("cancellation comment", comment,
			fmt.Sprintf("is required with the reason %s", reason))
	}
	return nil
}

// ValidateDCIContractTerm validates the contract term of a DCI.
func ValidateDCIContractTerm(term int) error {
	if !slices.Contains(ValidDCIContractTerms, term) {
		return NewValidationError("contract term", term, fmt.Sprintf("must be one of: %v", ValidDCIContractTerms))
	}
	return nil
}

// ValidateDCISpeed validates the speed of a DCI against the speeds the product is sold at.
func ValidateDCISpeed(speed int) error {
	if !slices.Contains(ValidDCISpeeds, speed) {
		return NewValidationError("speed", speed, fmt.Sprintf("must be one of: %v", ValidDCISpeeds))
	}
	return nil
}

// ValidateDCIName validates the name of a DCI. The API checks the rest of the name's format.
func ValidateDCIName(name string) error {
	if strings.TrimSpace(name) == "" {
		return NewValidationError("DCI name", name, "cannot be empty")
	}
	return nil
}

// ValidateDCIServiceLevelReference validates the service level reference of a DCI. An empty reference is valid.
func ValidateDCIServiceLevelReference(reference string) error {
	if utf8.RuneCountInString(reference) > MaxDCIServiceLevelReferenceLength {
		return NewValidationError("service level reference", reference,
			fmt.Sprintf("cannot exceed %d characters", MaxDCIServiceLevelReferenceLength))
	}
	return nil
}

// NormalizeDiversityZone trims a diversity zone and changes it to lowercase,
// which is the form the API returns.
func NormalizeDiversityZone(zone string) string {
	return strings.ToLower(strings.TrimSpace(zone))
}

// ValidateDiversityZone validates a diversity zone. An empty zone is valid:
// Megaport then selects the zone. The API does not refuse an unknown zone. It
// ignores the value and selects a zone, so the check must be made here.
func ValidateDiversityZone(field, zone string) error {
	if zone == "" || slices.Contains(ValidDiversityZones, zone) {
		return nil
	}
	return NewValidationError(field, zone,
		fmt.Sprintf("must be one of: %s, or empty to let Megaport select the diversity zone", strings.Join(ValidDiversityZones, ", ")))
}

// ValidateDCIRequest validates a DCI buy request before it is sent. The speed
// of the DCI is req.RateLimit. It does not call the API, so it cannot check
// that both locations offer a Port that can carry the speed.
func ValidateDCIRequest(req *megaport.BuyDCIRequest) error {
	if err := ValidateDCIName(req.Name); err != nil {
		return err
	}
	if req.AEndLocationID <= 0 {
		return NewValidationError("A-End location ID", req.AEndLocationID, "must be a positive integer")
	}
	if req.BEndLocationID <= 0 {
		return NewValidationError("B-End location ID", req.BEndLocationID, "must be a positive integer")
	}
	// A DCI joins two data centers. The API accepts the same location at both
	// ends, but the Portal does not offer it, so the CLI refuses it.
	if req.AEndLocationID == req.BEndLocationID {
		return NewValidationError("B-End location ID", req.BEndLocationID, "must be different from the A-End location ID")
	}
	if err := ValidateDCISpeed(req.RateLimit); err != nil {
		return err
	}
	if err := ValidateDCIContractTerm(req.Term); err != nil {
		return err
	}
	if err := ValidateDCIServiceLevelReference(req.ServiceLevelReference); err != nil {
		return err
	}
	if err := ValidateDiversityZone("A-End diversity zone", req.AEndDiversityZone); err != nil {
		return err
	}
	return ValidateDiversityZone("B-End diversity zone", req.BEndDiversityZone)
}
