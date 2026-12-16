// Package validation provides validation functions for Megaport resources and configurations.
// It contains utilities to validate inputs for Megaport API calls, ensuring that input parameters
// meet required criteria before they are submitted to the API.
package validation

import (
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"time"
)

// The diversity zones of a location. A Port in one zone and a Port in the
// other zone do not share hardware.
const (
	DiversityZoneRed  = "red"
	DiversityZoneBlue = "blue"
)

var (
	// ValidContractTerms lists the allowed contract term durations in months.
	// Matches the SDK's VALID_CONTRACT_TERMS; see TestValidContractTermsMatchSDK.
	ValidContractTerms = []int{1, 12, 24, 36, 48, 60}
	// ValidDCIContractTerms lists the contract terms in months the API accepts for a DCI.
	ValidDCIContractTerms = []int{12, 24, 36, 48, 60}
	// ValidDiversityZones lists the diversity zones the API accepts. An empty
	// value is also valid: Megaport then selects the diversity zone.
	ValidDiversityZones = []string{DiversityZoneRed, DiversityZoneBlue}
	// ValidDCISpeeds lists the speeds in Mbps a DCI is sold at, in ascending
	// order. It comes from DCIPortSpeeds, so the two cannot differ.
	ValidDCISpeeds = slices.Sorted(maps.Keys(DCIPortSpeeds))
	// DCIPortSpeeds gives, for each DCI speed, the Port speeds in Mbps that can
	// carry it, smallest first. The speed of a DCI is the rate limit of its VXC,
	// so it is not always a Port speed: a 25000 Mbps DCI uses 100000 Mbps Ports.
	// No API supplies this table, so it is a copy of the table the Portal holds.
	// Change it when the DCI product changes.
	DCIPortSpeeds = map[int][]int{
		1000:   {1000, 10000},
		10000:  {10000},
		25000:  {100000},
		50000:  {100000},
		100000: {100000},
		400000: {400000},
	}
	// ValidMCRPortSpeeds lists the supported MCR port speeds in Mbps.
	// Deliberately narrower than the SDK's VALID_MCR_PORT_SPEEDS: 400000 (400G) is
	// not orderable for MCR today, only for physical ports. See
	// TestValidMCRPortSpeedsSubsetOfSDK.
	ValidMCRPortSpeeds = []int{1000, 2500, 5000, 10000, 25000, 50000, 100000}
	// ValidPortSpeeds lists the supported port speeds in Mbps.
	ValidPortSpeeds = []int{1000, 10000, 100000}
	// ValidMVEProductSizes lists the supported MVE product sizes.
	ValidMVEProductSizes = []string{"SMALL", "MEDIUM", "LARGE", "X_LARGE_12"}
)

const (
	// MaxPortNameLength defines the maximum length of a port name in characters.
	MaxPortNameLength = 64
	// MaxAWSConnectionNameLength is the maximum allowed length of an AWS connection name.
	MaxAWSConnectionNameLength = 255
	// MaxMVENameLength defines the maximum length of an MVE name in characters.
	MaxMVENameLength = 64
	// AutoAssignVLAN indicates the VLAN should be automatically assigned by the system.
	AutoAssignVLAN = 0
	// UntaggedVLAN indicates packets should be untagged (no VLAN tag).
	UntaggedVLAN = -1
	// MinAssignableVLAN is the lowest VLAN ID that can be assigned to traffic.
	MinAssignableVLAN = 2
	// MaxAssignableVLAN is the highest VLAN ID that can typically be assigned by users.
	MaxAssignableVLAN = 4093
	// MaxVLAN is the maximum possible VLAN ID according to IEEE 802.1Q.
	MaxVLAN = 4094
	// ReservedVLAN identifies a VLAN ID that is reserved and cannot be used.
	ReservedVLAN = 1
	// MinASN is the minimum valid Autonomous System Number.
	MinASN int64 = 1
	// MaxASN is the maximum valid 32-bit Autonomous System Number.
	MaxASN int64 = 4294967295
)

// VLANHelpText returns a canonical human-readable description of valid VLAN values,
// derived from the VLAN constants defined in this package.
func VLANHelpText() string {
	return fmt.Sprintf("%d=auto-assign, %d=untagged, %d-%d for specific VLAN (%d is reserved)",
		AutoAssignVLAN, UntaggedVLAN, MinAssignableVLAN, MaxVLAN, ReservedVLAN)
}

// InnerVLANHelpText returns a canonical human-readable description of valid inner VLAN
// (Q-in-Q) values. Inner VLANs use 0 to mean "no inner VLAN" rather than "auto-assign".
func InnerVLANHelpText() string {
	return fmt.Sprintf("%d=none, %d=untagged, %d-%d for specific VLAN (%d is reserved)",
		AutoAssignVLAN, UntaggedVLAN, MinAssignableVLAN, MaxVLAN, ReservedVLAN)
}

// FormatIntSlice formats a slice of ints as a human-readable string.
// Example: []int{1, 12, 24, 36} → "1, 12, 24, or 36"
func FormatIntSlice(vals []int) string {
	if len(vals) == 0 {
		return ""
	}
	strs := make([]string, len(vals))
	for i, v := range vals {
		strs[i] = fmt.Sprintf("%d", v)
	}
	if len(strs) == 1 {
		return strs[0]
	}
	if len(strs) == 2 {
		return strs[0] + " or " + strs[1]
	}
	return strings.Join(strs[:len(strs)-1], ", ") + ", or " + strs[len(strs)-1]
}

// ValidateContractTerm validates if a contract term is one of the allowed values.
// Contract terms define the duration of the service commitment in months.
//
// Parameters:
//   - term: The contract term in months to validate
//
// Validation checks:
//   - Term must be one of the predefined valid values (ValidContractTerms)
//   - Typically valid values are 1, 12, 24, 36, 48, or 60 months
//
// Returns:
//   - A ValidationError if the term is not valid
//   - nil if the validation passes
func ValidateContractTerm(term int) error {
	for _, validTerm := range ValidContractTerms {
		if term == validTerm {
			return nil
		}
	}
	return NewValidationError("contract term", term,
		fmt.Sprintf("must be one of: %v", ValidContractTerms))
}

// ValidateMCRPortSpeed validates if a port speed is one of the allowed values for MCR.
// This function ensures that the specified port speed is supported for Megaport Cloud Routers.
//
// Parameters:
//   - speed: The port speed in Mbps to validate
//
// Validation checks:
//   - Speed must be one of the predefined valid values (ValidMCRPortSpeeds)
//   - Typically valid values are 1000, 2500, 5000, 10000, 25000, 50000, or 100000 Mbps
//
// Returns:
//   - A ValidationError if the speed is not valid
//   - nil if the validation passes
func ValidateMCRPortSpeed(speed int) error {
	for _, validSpeed := range ValidMCRPortSpeeds {
		if speed == validSpeed {
			return nil
		}
	}
	return NewValidationError("MCR port speed", speed,
		fmt.Sprintf("must be one of: %v", ValidMCRPortSpeeds))
}

// ValidatePortSpeed validates if a port speed is one of the allowed values for ports.
// This function ensures that the specified port speed is supported for Megaport physical ports.
//
// Parameters:
//   - speed: The port speed in Mbps to validate
//
// Validation checks:
//   - Speed must be one of the predefined valid values (ValidPortSpeeds)
//   - Typically valid values are 1000, 10000, or 100000 Mbps
//
// Returns:
//   - A ValidationError if the speed is not valid
//   - nil if the validation passes
func ValidatePortSpeed(speed int) error {
	for _, validSpeed := range ValidPortSpeeds {
		if speed == validSpeed {
			return nil
		}
	}
	return NewValidationError("port speed", speed,
		fmt.Sprintf("must be one of: %v", ValidPortSpeeds))
}

// ValidateVLAN validates if a VLAN ID is valid for use in Megaport configurations.
// This function ensures the VLAN ID meets the requirements of IEEE 802.1Q standards and Megaport-specific constraints.
//
// Parameters:
//   - vlan: The VLAN ID to validate
//
// Validation checks:
//   - VLAN must be one of the following:
//   - AutoAssignVLAN (0): System will auto-assign a VLAN
//   - UntaggedVLAN (-1): Packet will be untagged
//   - A value between MinAssignableVLAN (2) and MaxVLAN (4094) inclusive
//
// Returns:
//   - A ValidationError if the VLAN ID is not valid
//   - nil if the validation passes
func ValidateVLAN(vlan int) error {
	if vlan == AutoAssignVLAN || vlan == UntaggedVLAN || (vlan >= MinAssignableVLAN && vlan <= MaxVLAN) {
		return nil
	}
	return NewValidationError("VLAN ID", vlan, fmt.Sprintf("must be %d, %d, or between %d-%d", AutoAssignVLAN, UntaggedVLAN, MinAssignableVLAN, MaxVLAN))
}

// ValidateRateLimit validates if a rate limit is a positive integer.
// This function ensures the rate limit value is valid for bandwidth constraints.
//
// Parameters:
//   - rateLimit: The rate limit in Mbps to validate
//
// Validation checks:
//   - Rate limit must be a positive integer (greater than zero)
//   - Rate limit represents bandwidth in Mbps
//
// Returns:
//   - A ValidationError if the rate limit is not valid
//   - nil if the validation passes
func ValidateRateLimit(rateLimit int) error {
	if rateLimit <= 0 {
		return NewValidationError("rate limit", rateLimit, "must be a positive integer")
	}
	return nil
}

// maxSupportedASNForInt returns the largest ASN value representable by the
// current build target's int type, capped at MaxASN. On 64-bit targets this
// is MaxASN (4294967295); on 32-bit targets (e.g. js/wasm) it is math.MaxInt32.
func maxSupportedASNForInt() int64 {
	maxInt := int64(^uint(0) >> 1)
	if maxInt < MaxASN {
		return maxInt
	}
	return MaxASN
}

// ValidateASN validates if an ASN (Autonomous System Number) is within the
// supported range for the current build target.
//
// Parameters:
//   - asn: The ASN to validate
//
// Validation checks:
//   - ASN must be between MinASN (1) and the lesser of MaxASN (4294967295)
//     and the current target's maximum int value, inclusive.
//
// Returns:
//   - A ValidationError if the ASN is not valid
//   - nil if the validation passes
func ValidateASN(asn int) error {
	v := int64(asn)
	maxASN := maxSupportedASNForInt()
	if v < MinASN || v > maxASN {
		return NewValidationError("ASN", asn,
			fmt.Sprintf("must be between %d and %d", MinASN, maxASN))
	}
	return nil
}

// ValidateMACAddress validates if a string is a valid EUI-48 MAC address.
//
// Parameters:
//   - mac: The MAC address string to validate
//
// Validation checks:
//   - MAC address must not be empty
//   - Must be parseable as a hardware address by net.ParseMAC (colon-separated,
//     hyphen-separated, or dot-separated formats)
//   - Must be exactly 6 bytes (EUI-48)
//
// Returns:
//   - A ValidationError if the MAC address is not valid
//   - nil if the validation passes
func ValidateMACAddress(mac string) error {
	if mac == "" {
		return NewValidationError("MAC address", mac, "cannot be empty")
	}
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return NewValidationError("MAC address", mac, "must be a valid MAC address (e.g. 00:11:22:33:44:55)")
	}
	if len(hw) != 6 {
		return NewValidationError("MAC address", mac, "must be a 6-byte (EUI-48) MAC address")
	}
	return nil
}

// ValidateDateRange validates that a start and end date pair is complete, well-formed, and ordered.
// Both dates must be provided together in YYYY-MM-DD format, and the end date must be after the start date.
func ValidateDateRange(startDate, endDate string) error {
	if startDate == "" && endDate == "" {
		return nil
	}
	if startDate == "" || endDate == "" {
		missing := "start-date"
		if startDate != "" {
			missing = "end-date"
		}
		return NewValidationError("date range", missing, "both --start-date and --end-date must be provided together")
	}
	startTime, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return NewValidationError("start-date", startDate, "must be in YYYY-MM-DD format")
	}
	endTime, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return NewValidationError("end-date", endDate, "must be in YYYY-MM-DD format")
	}
	if !endTime.After(startTime) {
		return NewValidationError("date range", fmt.Sprintf("%s to %s", startDate, endDate), "end date must be after start date")
	}
	return nil
}

// ExtractFieldsWithTypes extracts fields from a configuration map according to their expected types.
// This helper function is used to convert untyped map data (typically from JSON deserialization)
// to correctly typed fields for further processing or validation. It handles type conversion
// intelligently based on the specified expected types.
//
// Parameters:
//   - config: A map containing mixed type values, typically from JSON deserialization
//   - fields: A map where key is the field name and value is the expected type name
//
// Supported type names in the fields map:
//   - "string": Extracts the value as a string
//   - "int": Extracts the value as an integer
//   - "bool": Extracts the value as a boolean
//   - "string_slice": Extracts the value as a slice of strings/interfaces
//   - "map_slice": Extracts the value as a slice of map[string]interface{}
//
// The function calls the appropriate type conversion helper function for each field
// based on the specified expected type.
//
// Returns:
//   - A new map with the extracted values, correctly typed according to the fields map
//
// Example:
//
//	config := map[string]interface{}{
//	    "name": "test",
//	    "port": 8080,
//	    "enabled": true,
//	    "tags": []interface{}{"tag1", "tag2"},
//	}
//	fields := map[string]string{
//	    "name": "string",
//	    "port": "int",
//	    "enabled": "bool",
//	    "tags": "string_slice",
//	}
//	result := ExtractFieldsWithTypes(config, fields)
//	// result will contain the extracted values with proper types
func ExtractFieldsWithTypes(config map[string]interface{}, fields map[string]string) map[string]interface{} {
	result := make(map[string]interface{})
	for field, fieldType := range fields {
		switch fieldType {
		case "string":
			val, _ := GetStringFromInterface(config[field])
			result[field] = val
		case "int":
			val, _ := GetIntFromInterface(config[field])
			result[field] = val
		case "bool":
			val, _ := GetBoolFromInterface(config[field])
			result[field] = val
		case "string_slice":
			val, _ := GetSliceInterfaceFromInterface(config[field])
			result[field] = val
		case "map_slice":
			val, _ := GetSliceMapStringInterfaceFromInterface(config[field])
			result[field] = val
		}
	}
	return result
}
