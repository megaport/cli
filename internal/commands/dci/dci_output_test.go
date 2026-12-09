package dci

import (
	"encoding/json"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/output"
	megaport "github.com/megaport/megaportgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintDCIList(t *testing.T) {
	dcis := []*megaport.SolutionSummary{
		{UID: "dci-1", Name: "Sydney to Melbourne", ContractTermMonths: 12, Active: true, ServiceLevelReference: "PO-1"},
		{UID: "dci-2", Name: "London to Paris", ContractTermMonths: 36, Active: true, Locked: true},
		{UID: "dci-3", Name: "No Term"},
	}

	t.Run("table", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIList(dcis, "table", true))
		})
		for _, want := range []string{"UID", "NAME", "TERM", "ACTIVE", "LOCKED", "SERVICE LEVEL", "dci-1", "Sydney to Melbourne", "PO-1", "dci-2", "36"} {
			assert.Contains(t, out, want)
		}
	})

	t.Run("JSON", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIList(dcis, "json", true))
		})
		var got []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(out), &got))
		require.Len(t, got, 3)
		assert.Equal(t, "dci-1", got[0]["uid"])
		assert.Equal(t, float64(12), got[0]["term"])
		// No term from the API is null, as in `dci get`, not 0.
		value, present := got[2]["term"]
		assert.True(t, present, "term must be in the JSON")
		assert.Nil(t, value, "term must be null")
		assert.Equal(t, "PO-1", got[0]["service_level_reference"])
		assert.Equal(t, true, got[1]["locked"])
	})

	t.Run("CSV", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIList(dcis, "csv", true))
		})
		assert.Contains(t, out, "dci-1,Sydney to Melbourne,12,true,false,PO-1")
	})

	t.Run("nil DCI", func(t *testing.T) {
		err := printDCIList([]*megaport.SolutionSummary{nil}, "table", true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid DCI: nil value")
	})
}

func TestToDCIOutput(t *testing.T) {
	rate := 1500.0

	t.Run("with the billable", func(t *testing.T) {
		out, err := toDCIOutput(testDCI(), &megaport.SolutionBillable{
			ContractTermMonths: 24,
			AutoRenewTerm:      true,
			Price:              &megaport.SolutionPrice{Currency: "USD", MonthlyRate: &rate},
		})
		require.NoError(t, err)
		assert.Equal(t, testDCIUID, out.UID)
		assert.Equal(t, "Sydney to Melbourne", out.Name)
		assert.Equal(t, "LIVE", out.ProvisioningStatus)
		require.NotNil(t, out.Speed)
		assert.Equal(t, 10000, *out.Speed)
		require.NotNil(t, out.ALocationID)
		assert.Equal(t, 123, *out.ALocationID)
		require.NotNil(t, out.BLocationID)
		assert.Equal(t, 456, *out.BLocationID)
		require.NotNil(t, out.Term)
		assert.Equal(t, 24, *out.Term)
		require.NotNil(t, out.AutoRenew)
		assert.True(t, *out.AutoRenew)
		require.NotNil(t, out.MonthlyRate)
		assert.Equal(t, json.Number("1500.00"), *out.MonthlyRate)
		require.NotNil(t, out.Currency)
		assert.Equal(t, "USD", *out.Currency)
		assert.Equal(t, "port-a-uid", out.AEndPortUID)
		assert.Equal(t, "port-b-uid", out.BEndPortUID)
		assert.Equal(t, "vxc-uid", out.VXCUID)
	})

	t.Run("without the billable", func(t *testing.T) {
		out, err := toDCIOutput(testDCI(), nil)
		require.NoError(t, err)
		// nil, not 0 and false: the term and the auto-renew setting are unknown.
		assert.Nil(t, out.Term)
		assert.Nil(t, out.AutoRenew)
		assert.Nil(t, out.MonthlyRate)
		assert.Nil(t, out.Currency)
	})

	t.Run("price without a rate", func(t *testing.T) {
		out, err := toDCIOutput(testDCI(), &megaport.SolutionBillable{
			ContractTermMonths: 12,
			Price:              &megaport.SolutionPrice{Currency: "USD"},
		})
		require.NoError(t, err)
		require.NotNil(t, out.Term)
		assert.Equal(t, 12, *out.Term)
		require.NotNil(t, out.AutoRenew)
		assert.False(t, *out.AutoRenew)
		assert.Nil(t, out.MonthlyRate)
		require.NotNil(t, out.Currency)
		assert.Equal(t, "USD", *out.Currency)
	})

	t.Run("DCI without members", func(t *testing.T) {
		out, err := toDCIOutput(&megaport.Solution{UID: testDCIUID}, nil)
		require.NoError(t, err)
		assert.Empty(t, out.AEndPortUID)
		assert.Empty(t, out.BEndPortUID)
		assert.Empty(t, out.VXCUID)
	})

	// The API sends null for the speed and the location IDs until Megaport
	// creates the VXC of the DCI. The SDK sets 0, and the output sets nil.
	t.Run("DCI before its VXC exists", func(t *testing.T) {
		out, err := toDCIOutput(&megaport.Solution{UID: testDCIUID}, nil)
		require.NoError(t, err)
		assert.Nil(t, out.Speed)
		assert.Nil(t, out.ALocationID)
		assert.Nil(t, out.BLocationID)

		jsonOut := output.CaptureOutput(func() {
			assert.NoError(t, printDCI(&megaport.Solution{UID: testDCIUID}, nil, "json", true))
		})
		var got []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(jsonOut), &got))
		require.Len(t, got, 1)
		for _, key := range []string{"speed", "a_end_location_id", "b_end_location_id"} {
			value, present := got[0][key]
			assert.True(t, present, "%s must be in the JSON", key)
			assert.Nil(t, value, "%s must be null", key)
		}
	})

	t.Run("nil DCI", func(t *testing.T) {
		_, err := toDCIOutput(nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid DCI: nil value")
	})
}

func TestPrintDCI_Table(t *testing.T) {
	out := output.CaptureOutput(func() {
		assert.NoError(t, printDCI(testDCI(), nil, "table", true))
	})
	for _, want := range []string{"UID", "NAME", "STATUS", "SPEED", "TERM", "MONTHLY RATE", "CURRENCY", "LOCKED", "A-END PORT UID", "B-END PORT UID", "VXC UID"} {
		assert.Contains(t, out, want)
	}
	// The table leaves out the fields marked header:"-".
	assert.NotContains(t, out, "PO-1234")
}

func TestPrintDCI_JSON(t *testing.T) {
	out := output.CaptureOutput(func() {
		assert.NoError(t, printDCI(testDCI(), &megaport.SolutionBillable{AutoRenewTerm: true}, "json", true))
	})
	var got []map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.Len(t, got, 1)
	// JSON keeps the fields that the table leaves out.
	assert.Equal(t, float64(123), got[0]["a_end_location_id"])
	assert.Equal(t, float64(456), got[0]["b_end_location_id"])
	assert.Equal(t, true, got[0]["auto_renew"])
	assert.Equal(t, true, got[0]["active"])
	assert.Equal(t, "PO-1234", got[0]["service_level_reference"])
}

// XML leaves out the fields marked header:"-", as the table does, and CSV
// keeps them, as JSON does. The note of `dci get` depends on this.
func TestPrintDCI_HiddenFieldsByFormat(t *testing.T) {
	hidden := []string{"a_end_location_id", "b_end_location_id", "auto_renew", "active", "service_level_reference"}

	xmlOut := output.CaptureOutput(func() {
		assert.NoError(t, printDCI(testDCI(), nil, "xml", true))
	})
	csvOut := output.CaptureOutput(func() {
		assert.NoError(t, printDCI(testDCI(), nil, "csv", true))
	})
	for _, field := range hidden {
		assert.NotContains(t, xmlOut, "<"+field+">", "XML must leave out %s", field)
		assert.Contains(t, csvOut, field, "CSV must keep %s", field)
	}
}

// Without the billable, JSON shows null for the term, the auto-renew setting,
// the monthly rate, and the currency. The table and CSV leave them blank.
func TestPrintDCI_WithoutBillable(t *testing.T) {
	t.Run("JSON", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCI(testDCI(), nil, "json", true))
		})
		var got []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(out), &got))
		require.Len(t, got, 1)
		for _, key := range []string{"term", "auto_renew", "monthly_rate", "currency"} {
			value, present := got[0][key]
			assert.True(t, present, "%s must be in the JSON", key)
			assert.Nil(t, value, "%s must be null", key)
		}
	})

	t.Run("CSV", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCI(testDCI(), nil, "csv", true))
		})
		// The location IDs, then an empty term, auto-renew setting, monthly rate
		// and currency, then locked.
		assert.Contains(t, out, "123,456,,,,,false")
	})
}

func TestPrintDCI_Nil(t *testing.T) {
	err := printDCI(nil, nil, "table", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid DCI: nil value")
}

func TestPrintDCIStatus(t *testing.T) {
	t.Run("JSON", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIStatus(testDCI(), "json", true))
		})
		var got []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(out), &got))
		require.Len(t, got, 1)
		assert.Equal(t, testDCIUID, got[0]["uid"])
		assert.Equal(t, "LIVE", got[0]["status"])
		assert.Equal(t, "DCI", got[0]["type"])
		assert.Equal(t, float64(10000), got[0]["speed"])
	})

	t.Run("JSON before the VXC exists", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIStatus(&megaport.Solution{UID: testDCIUID, Type: megaport.SolutionTypeDCI}, "json", true))
		})
		var got []map[string]interface{}
		require.NoError(t, json.Unmarshal([]byte(out), &got))
		require.Len(t, got, 1)
		value, present := got[0]["speed"]
		assert.True(t, present, "speed must be in the JSON")
		assert.Nil(t, value, "speed must be null")
	})

	t.Run("table", func(t *testing.T) {
		out := output.CaptureOutput(func() {
			assert.NoError(t, printDCIStatus(testDCI(), "table", true))
		})
		for _, want := range []string{"UID", "NAME", "STATUS", "TYPE", "SPEED", testDCIUID, "LIVE"} {
			assert.Contains(t, out, want)
		}
	})

	t.Run("nil DCI", func(t *testing.T) {
		err := printDCIStatus(nil, "table", true)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid DCI: nil value")
	})
}
