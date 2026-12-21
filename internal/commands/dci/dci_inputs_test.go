package dci

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertUsageError(t *testing.T, err error) {
	t.Helper()
	var cliErr *exitcodes.CLIError
	require.True(t, errors.As(err, &cliErr), "expected a CLI error, got %T", err)
	assert.Equal(t, exitcodes.Usage, cliErr.Code)
}

func TestProcessJSONDCIInput(t *testing.T) {
	t.Run("all fields", func(t *testing.T) {
		req, err := processJSONDCIInput(`{
			"name": "My DCI", "aEndLocationId": 123, "bEndLocationId": 456, "speed": 10000, "term": 12,
			"autoRenewTerm": true, "serviceLevelReference": "PO-1",
			"aEndDiversityZone": "blue", "bEndDiversityZone": "red"
		}`, "")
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

	t.Run("from a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "dci.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"name":"File DCI","aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":36}`), 0o600))

		req, err := processJSONDCIInput("", path)
		require.NoError(t, err)
		assert.Equal(t, "File DCI", req.Name)
		assert.Equal(t, 36, req.Term)
	})

	t.Run("malformed JSON is a usage error", func(t *testing.T) {
		_, err := processJSONDCIInput(`{"name":`, "")
		require.Error(t, err)
		assertUsageError(t, err)
	})

	t.Run("content after the JSON object is a usage error", func(t *testing.T) {
		order := `{"name":"My DCI","aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":12}`
		for _, trailing := range []string{` {"term":36}`, ` ]`, ` x`} {
			_, err := processJSONDCIInput(order+trailing, "")
			require.Error(t, err, trailing)
			assertUsageError(t, err)
			assert.Contains(t, err.Error(), "unexpected content after the JSON object")
		}

		_, err := processJSONDCIInput(order+" \n", "")
		require.NoError(t, err, "white space after the object is valid")
	})

	t.Run("unknown field is a usage error", func(t *testing.T) {
		_, err := processJSONDCIInput(`{"name":"My DCI","aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":12,"sped":1}`, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sped")
		assertUsageError(t, err)
	})

	t.Run("missing file is a usage error", func(t *testing.T) {
		_, err := processJSONDCIInput("", filepath.Join(t.TempDir(), "missing.json"))
		require.Error(t, err)
		assertUsageError(t, err)
	})

	validationTests := []struct {
		name     string
		json     string
		expected string
	}{
		{"missing name", `{"aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":12}`, "DCI name"},
		{"missing A-End location", `{"name":"My DCI","bEndLocationId":2,"speed":1000,"term":12}`, "A-End location ID"},
		{"missing B-End location", `{"name":"My DCI","aEndLocationId":1,"speed":1000,"term":12}`, "B-End location ID"},
		{"missing speed", `{"name":"My DCI","aEndLocationId":1,"bEndLocationId":2,"term":12}`, "speed"},
		{"invalid term", `{"name":"My DCI","aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":1}`, "contract term"},
	}
	for _, tt := range validationTests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := processJSONDCIInput(tt.json, "")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expected)
		})
	}
}

func TestProcessFlagDCIInput(t *testing.T) {
	t.Run("all flags", func(t *testing.T) {
		cmd := newDCICommand(t, "buy")
		testutil.SetFlags(t, cmd, map[string]string{
			"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
			"speed": "10000", "term": "24", "auto-renew": "true",
			"service-level-reference": "PO-1", "a-end-diversity-zone": "blue", "b-end-diversity-zone": "red",
		})

		req, err := processFlagDCIInput(cmd)
		require.NoError(t, err)
		assert.Equal(t, "My DCI", req.Name)
		assert.Equal(t, 123, req.AEndLocationID)
		assert.Equal(t, 456, req.BEndLocationID)
		assert.Equal(t, 10000, req.RateLimit)
		assert.Equal(t, 24, req.Term)
		assert.True(t, req.AutoRenewTerm)
		assert.Equal(t, "PO-1", req.ServiceLevelReference)
		assert.Equal(t, "blue", req.AEndDiversityZone)
		assert.Equal(t, "red", req.BEndDiversityZone)
	})

	t.Run("service level reference too long", func(t *testing.T) {
		cmd := newDCICommand(t, "buy")
		testutil.SetFlags(t, cmd, map[string]string{
			"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
			"speed": "10000", "term": "12", "service-level-reference": strings.Repeat("x", 256),
		})

		_, err := processFlagDCIInput(cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service level reference")
	})

	t.Run("text fields are trimmed and diversity zones are lowercase", func(t *testing.T) {
		cmd := newDCICommand(t, "buy")
		testutil.SetFlags(t, cmd, map[string]string{
			"name": " My DCI ", "a-end-location-id": "123", "b-end-location-id": "456",
			"speed": "10000", "term": "12", "service-level-reference": " PO-1 ",
			"a-end-diversity-zone": "Red", "b-end-diversity-zone": " BLUE ",
		})

		req, err := processFlagDCIInput(cmd)
		require.NoError(t, err)
		assert.Equal(t, "My DCI", req.Name)
		assert.Equal(t, "PO-1", req.ServiceLevelReference)
		assert.Equal(t, "red", req.AEndDiversityZone)
		assert.Equal(t, "blue", req.BEndDiversityZone)
	})

	t.Run("unknown diversity zone", func(t *testing.T) {
		cmd := newDCICommand(t, "buy")
		testutil.SetFlags(t, cmd, map[string]string{
			"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
			"speed": "10000", "term": "12", "b-end-diversity-zone": "gren",
		})

		_, err := processFlagDCIInput(cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "B-End diversity zone")
	})
}

// The JSON input mode normalizes and validates the diversity zones as the flags do.
func TestProcessJSONDCIInput_DiversityZone(t *testing.T) {
	base := `{"name":"My DCI","aEndLocationId":123,"bEndLocationId":456,"speed":10000,"term":12,`

	req, err := processJSONDCIInput(base+`"aEndDiversityZone":"RED"}`, "")
	require.NoError(t, err)
	assert.Equal(t, "red", req.AEndDiversityZone)
	assert.Empty(t, req.BEndDiversityZone)

	_, err = processJSONDCIInput(base+`"aEndDiversityZone":"gren"}`, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "A-End diversity zone")
}

func TestNewDCIUpdate(t *testing.T) {
	str := func(s string) *string { return &s }

	t.Run("both fields are trimmed", func(t *testing.T) {
		update, err := newDCIUpdate(str("  New Name  "), str("\tPO-1 \n"))
		require.NoError(t, err)
		assert.Equal(t, str("New Name"), update.Name)
		assert.Equal(t, str("PO-1"), update.ServiceLevelReference)
	})

	t.Run("a nil field stays nil", func(t *testing.T) {
		update, err := newDCIUpdate(str("New Name"), nil)
		require.NoError(t, err)
		assert.Nil(t, update.ServiceLevelReference)
	})

	t.Run("a reference of only spaces becomes empty", func(t *testing.T) {
		update, err := newDCIUpdate(nil, str("   "))
		require.NoError(t, err)
		assert.Equal(t, str(""), update.ServiceLevelReference)
	})

	t.Run("a name of only spaces is refused", func(t *testing.T) {
		_, err := newDCIUpdate(str("   "), nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DCI name")
	})

	t.Run("the input is not changed", func(t *testing.T) {
		name := "  New Name  "
		_, err := newDCIUpdate(&name, nil)
		require.NoError(t, err)
		assert.Equal(t, "  New Name  ", name)
	})

	t.Run("no fields", func(t *testing.T) {
		_, err := newDCIUpdate(nil, nil)
		require.ErrorIs(t, err, errNoDCIUpdateField)
		assertUsageError(t, err)
	})
}

func TestProcessJSONUpdateDCIInput(t *testing.T) {
	t.Run("name only leaves the reference nil", func(t *testing.T) {
		update, err := processJSONUpdateDCIInput(`{"name":"New Name"}`, "")
		require.NoError(t, err)
		require.NotNil(t, update.Name)
		assert.Equal(t, "New Name", *update.Name)
		assert.Nil(t, update.ServiceLevelReference)
	})

	t.Run("an empty reference clears it", func(t *testing.T) {
		update, err := processJSONUpdateDCIInput(`{"serviceLevelReference":""}`, "")
		require.NoError(t, err)
		assert.Nil(t, update.Name)
		require.NotNil(t, update.ServiceLevelReference)
		assert.Empty(t, *update.ServiceLevelReference)
	})

	t.Run("no fields", func(t *testing.T) {
		_, err := processJSONUpdateDCIInput(`{}`, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least one field must be updated")
	})

	t.Run("empty name", func(t *testing.T) {
		_, err := processJSONUpdateDCIInput(`{"name":""}`, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DCI name")
	})

	t.Run("unknown field is a usage error", func(t *testing.T) {
		_, err := processJSONUpdateDCIInput(`{"term":24}`, "")
		require.Error(t, err)
		assertUsageError(t, err)
	})
}

func TestProcessFlagUpdateDCIInput(t *testing.T) {
	t.Run("only a changed flag is set", func(t *testing.T) {
		cmd := newDCICommand(t, "update")
		testutil.SetFlags(t, cmd, map[string]string{"name": "New Name"})

		update, err := processFlagUpdateDCIInput(cmd)
		require.NoError(t, err)
		require.NotNil(t, update.Name)
		assert.Equal(t, "New Name", *update.Name)
		assert.Nil(t, update.ServiceLevelReference)
	})

	t.Run("an explicit empty reference clears it", func(t *testing.T) {
		cmd := newDCICommand(t, "update")
		testutil.SetFlags(t, cmd, map[string]string{"service-level-reference": ""})

		update, err := processFlagUpdateDCIInput(cmd)
		require.NoError(t, err)
		require.NotNil(t, update.ServiceLevelReference)
		assert.Empty(t, *update.ServiceLevelReference)
	})

	t.Run("no flags", func(t *testing.T) {
		_, err := processFlagUpdateDCIInput(newDCICommand(t, "update"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least one field must be updated")
	})

	t.Run("reference too long", func(t *testing.T) {
		cmd := newDCICommand(t, "update")
		testutil.SetFlags(t, cmd, map[string]string{"service-level-reference": strings.Repeat("x", 256)})

		_, err := processFlagUpdateDCIInput(cmd)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "service level reference")
	})
}
