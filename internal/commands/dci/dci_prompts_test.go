package dci

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockPromptSequence answers each prompt with the next response. The response
// "ERROR" makes the prompt fail.
func mockPromptSequence(responses ...string) func(string, string, bool) (string, error) {
	idx := 0
	return func(_, _ string, _ bool) (string, error) {
		if idx >= len(responses) {
			return "", fmt.Errorf("unexpected prompt call #%d", idx)
		}
		val := responses[idx]
		idx++
		if val == "ERROR" {
			return "", fmt.Errorf("simulated prompt error")
		}
		return val, nil
	}
}

// setMockPrompt replaces the resource prompt with one that gives the responses
// in order. It restores the original prompt when the test ends.
func setMockPrompt(t *testing.T, responses ...string) {
	t.Helper()
	original := utils.GetResourcePrompt()
	t.Cleanup(func() { utils.SetResourcePrompt(original) })
	utils.SetResourcePrompt(mockPromptSequence(responses...))
}

func TestPromptForDCIDetails(t *testing.T) {
	orig := utils.GetResourcePrompt()
	defer utils.SetResourcePrompt(orig)

	t.Run("all fields", func(t *testing.T) {
		utils.SetResourcePrompt(mockPromptSequence(" My DCI ", "123", "456", "10000", "12", "yes", " PO-1 ", "blue", "red"))

		req, err := promptForDCIDetails(true)
		require.NoError(t, err)
		assert.Equal(t, "My DCI", req.Name)
		assert.Equal(t, 123, req.AEndLocationID)
		assert.Equal(t, 456, req.BEndLocationID)
		assert.Equal(t, 10000, req.RateLimit)
		assert.Equal(t, 12, req.Term)
		assert.True(t, req.AutoRenewTerm)
		assert.Equal(t, "PO-1", req.ServiceLevelReference)
		assert.Equal(t, "blue", req.AEndDiversityZone)
		assert.Equal(t, "red", req.BEndDiversityZone)
	})

	t.Run("optional fields left empty", func(t *testing.T) {
		utils.SetResourcePrompt(mockPromptSequence("My DCI", "123", "456", "10000", "36", "", "", "", ""))

		req, err := promptForDCIDetails(true)
		require.NoError(t, err)
		assert.False(t, req.AutoRenewTerm)
		assert.Empty(t, req.ServiceLevelReference)
		assert.Empty(t, req.AEndDiversityZone)
		assert.Empty(t, req.BEndDiversityZone)
	})

	errorTests := []struct {
		name      string
		responses []string
		expected  string
	}{
		{"empty name", []string{" "}, "DCI name is required"},
		{"empty A-End location", []string{"My DCI", ""}, "A-End location ID is required"},
		{"A-End location not a number", []string{"My DCI", "abc"}, "A-End location ID"},
		{"empty B-End location", []string{"My DCI", "123", ""}, "B-End location ID is required"},
		{"empty speed", []string{"My DCI", "123", "456", ""}, "speed is required"},
		{"empty term", []string{"My DCI", "123", "456", "10000", ""}, "term is required"},
		{"invalid auto-renew", []string{"My DCI", "123", "456", "10000", "12", "maybe"}, "maybe"},
		// Each of these answers is refused immediately after its prompt. A later
		// prompt fails the test with "unexpected prompt call".
		{"A-End location not positive", []string{"My DCI", "0"}, "A-End location ID"},
		{"B-End location not positive", []string{"My DCI", "123", "-1"}, "B-End location ID"},
		{"same location at both ends", []string{"My DCI", "123", "123"}, "must be different from the A-End location ID"},
		{"invalid speed", []string{"My DCI", "123", "456", "40000"}, "must be one of"},
		{"invalid term", []string{"My DCI", "123", "456", "10000", "1"}, "contract term"},
		{"service level reference too long", []string{"My DCI", "123", "456", "10000", "12", "", strings.Repeat("x", 256)}, "service level reference"},
		{"invalid A-End diversity zone", []string{"My DCI", "123", "456", "10000", "12", "", "", "green"}, "A-End diversity zone"},
		{"invalid B-End diversity zone", []string{"My DCI", "123", "456", "10000", "12", "", "", "", "green"}, "B-End diversity zone"},
		{"prompt error on the name", []string{"ERROR"}, "simulated prompt error"},
		{"prompt error on the term", []string{"My DCI", "123", "456", "10000", "ERROR"}, "simulated prompt error"},
		{"prompt error on the reference", []string{"My DCI", "123", "456", "10000", "12", "", "ERROR"}, "simulated prompt error"},
		{"prompt error on a diversity zone", []string{"My DCI", "123", "456", "10000", "12", "", "", "", "ERROR"}, "simulated prompt error"},
	}
	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			utils.SetResourcePrompt(mockPromptSequence(tt.responses...))

			_, err := promptForDCIDetails(true)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expected)
		})
	}

	// An answer that the command refuses has the usage exit code, as the same
	// input has with flags and with JSON.
	usageTests := []struct {
		name      string
		responses []string
	}{
		{"empty name", []string{" "}},
		{"empty A-End location", []string{"My DCI", ""}},
		{"A-End location not a number", []string{"My DCI", "abc"}},
		{"A-End location not positive", []string{"My DCI", "0"}},
		{"invalid speed", []string{"My DCI", "123", "456", "40000"}},
		{"invalid term", []string{"My DCI", "123", "456", "10000", "1"}},
		{"invalid auto-renew", []string{"My DCI", "123", "456", "10000", "12", "maybe"}},
		{"invalid A-End diversity zone", []string{"My DCI", "123", "456", "10000", "12", "", "", "green"}},
	}
	for _, tt := range usageTests {
		t.Run("usage exit code: "+tt.name, func(t *testing.T) {
			utils.SetResourcePrompt(mockPromptSequence(tt.responses...))

			_, err := promptForDCIDetails(true)
			require.Error(t, err)
			// The command maps a CLIError with the usage code, and each
			// ValidationError, to the usage exit code.
			var cliErr *exitcodes.CLIError
			var validationErr *validation.ValidationError
			usage := (errors.As(err, &cliErr) && cliErr.Code == exitcodes.Usage) || errors.As(err, &validationErr)
			assert.True(t, usage, "error %q must have the usage exit code", err)
		})
	}
}

func TestPromptForUpdateDCIDetails(t *testing.T) {
	t.Run("both fields", func(t *testing.T) {
		setMockPrompt(t, " New Name ", " PO-2 ")

		update, err := promptForUpdateDCIDetails(true)
		require.NoError(t, err)
		require.NotNil(t, update.Name)
		require.NotNil(t, update.ServiceLevelReference)
		assert.Equal(t, "New Name", *update.Name)
		assert.Equal(t, "PO-2", *update.ServiceLevelReference)
	})

	t.Run("an empty answer leaves the field as it is", func(t *testing.T) {
		setMockPrompt(t, "New Name", "")

		update, err := promptForUpdateDCIDetails(true)
		require.NoError(t, err)
		require.NotNil(t, update.Name)
		assert.Nil(t, update.ServiceLevelReference)
	})

	t.Run("no fields", func(t *testing.T) {
		setMockPrompt(t, "", "")

		_, err := promptForUpdateDCIDetails(true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least one field must be updated")
	})

	t.Run("prompt error", func(t *testing.T) {
		setMockPrompt(t, "New Name", "ERROR")

		_, err := promptForUpdateDCIDetails(true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "simulated prompt error")
	})
}
