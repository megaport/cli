package dci

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/commands/config"
	"github.com/megaport/megaport-cli/internal/testutil"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListDCIs(t *testing.T) {
	solutions := []*megaport.SolutionSummary{
		{UID: "dci-1", Type: megaport.SolutionTypeDCI, Name: "Sydney to Melbourne", Active: true, ContractTermMonths: 12, ServiceLevelReference: "PO-1"},
		{UID: "dci-2", Type: megaport.SolutionTypeDCI, Name: "London to Paris", Active: true, Locked: true, ContractTermMonths: 36},
		{UID: "other-1", Type: "OTHER", Name: "Not a DCI", Active: true},
		nil,
	}

	tests := []struct {
		name            string
		flags           map[string]string
		format          string
		setupMock       func(*MockSolutionService)
		expectedError   string
		expectedOut     []string
		unexpectedOut   []string
		includeInactive bool
	}{
		{
			name:          "lists only DCIs",
			format:        "table",
			expectedOut:   []string{"dci-1", "Sydney to Melbourne", "dci-2", "London to Paris", "PO-1"},
			unexpectedOut: []string{"other-1", "Not a DCI"},
		},
		{
			name:          "name filter ignores case and matches inside the name",
			flags:         map[string]string{"name": "PARIS"},
			format:        "table",
			expectedOut:   []string{"dci-2"},
			unexpectedOut: []string{"dci-1"},
		},
		{
			name:          "limit",
			flags:         map[string]string{"limit": "1"},
			format:        "table",
			expectedOut:   []string{"dci-1"},
			unexpectedOut: []string{"dci-2"},
		},
		{
			name:          "negative limit",
			flags:         map[string]string{"limit": "-1"},
			format:        "table",
			expectedError: "--limit must be a non-negative integer",
		},
		{
			name:            "include-inactive reaches the API",
			flags:           map[string]string{"include-inactive": "true"},
			format:          "table",
			expectedOut:     []string{"dci-1"},
			includeInactive: true,
		},
		{
			name:        "JSON",
			format:      "json",
			expectedOut: []string{`"uid": "dci-1"`, `"locked": true`, `"term": 36`},
		},
		{
			name:   "no DCIs, table",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.ListSolutionsResult = []*megaport.SolutionSummary{{UID: "other-1", Type: "OTHER"}}
			},
			expectedOut: []string{"No DCIs found"},
		},
		{
			name:   "no DCIs, JSON",
			format: "json",
			setupMock: func(m *MockSolutionService) {
				m.ListSolutionsResult = nil
			},
			expectedOut: []string{"[]"},
		},
		{
			name:   "API error",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.ListSolutionsErr = fmt.Errorf("service unavailable")
			},
			expectedError: "failed to list DCIs: service unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{ListSolutionsResult: solutions}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			setupMock(t, mock)

			cmd := newDCICommand(t, "list")
			testutil.SetFlags(t, cmd, tt.flags)

			var err error
			out := output.CaptureOutput(func() {
				err = ListDCIs(cmd, nil, true, tt.format)
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.expectedOut {
				assert.Contains(t, out, want)
			}
			for _, unwanted := range tt.unexpectedOut {
				assert.NotContains(t, out, unwanted)
			}
			require.NotNil(t, mock.CapturedListRequest)
			assert.Equal(t, tt.includeInactive, mock.CapturedListRequest.IncludeInactive)
		})
	}
}

func TestGetDCI(t *testing.T) {
	rate := 1234.5

	tests := []struct {
		name          string
		format        string
		setupMock     func(*MockSolutionService)
		expectedError string
		expectedOut   []string
	}{
		{
			name:        "table shows the DCI, its term and price, and its members",
			format:      "table",
			expectedOut: []string{testDCIUID, "Sydney to Melbourne", "LIVE", "10000", "24", "1234.50", "USD", "port-a-uid", "port-b-uid", "vxc-uid"},
		},
		{
			name:   "billable failure still shows the DCI",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionBillableErr = fmt.Errorf("billable unavailable")
			},
			expectedOut: []string{testDCIUID, "port-a-uid", "vxc-uid", "Failed to get the term and price of DCI " + testDCIUID + ": billable unavailable"},
		},
		{
			name:   "API error",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = fmt.Errorf("not found")
			},
			expectedError: "failed to get DCI: not found",
		},
		{
			name:   "DCI not found names the dci list command",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = notFoundError()
			},
			expectedError: `DCI "` + testDCIUID + `" not found — run 'megaport-cli dci list' to see your DCIs`,
		},
		{
			name:   "permission error keeps the shared hint",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = &megaport.ErrorResponse{Response: &http.Response{StatusCode: http.StatusForbidden}}
			},
			expectedError: "permission denied",
		},
		{
			name:   "nil DCI",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.ForceNilGetSolution = true
			},
			expectedError: "no DCI found with UID: " + testDCIUID + " — run 'megaport-cli dci list' to see your DCIs",
		},
		{
			name:   "Solution of another type",
			format: "table",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult = &megaport.Solution{UID: testDCIUID, Type: "OTHER"}
			},
			expectedError: "is a OTHER, not a DCI — run 'megaport-cli dci list' to see your DCIs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{
				GetSolutionResult: testDCI(),
				GetSolutionBillableResult: &megaport.SolutionBillable{
					ContractTermMonths: 24,
					AutoRenewTerm:      true,
					Price:              &megaport.SolutionPrice{Currency: "USD", MonthlyRate: &rate},
				},
			}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			setupMock(t, mock)

			cmd := newDCICommand(t, "get")

			var err error
			out := output.CaptureOutput(func() {
				err = GetDCI(cmd, []string{testDCIUID}, true, tt.format)
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.expectedOut {
				assert.Contains(t, out, want)
			}
			assert.Equal(t, testDCIUID, mock.CapturedBillableUID, "get must read the billable of the same DCI")
		})
	}
}

// A failed read of the term and price must not look like "no term" and "no
// renewal" in JSON.
func TestGetDCI_JSON_BillableFailure(t *testing.T) {
	mock := &MockSolutionService{
		GetSolutionResult:      testDCI(),
		GetSolutionBillableErr: fmt.Errorf("billable unavailable"),
	}
	setupMock(t, mock)

	// Capture stdout only. The warning goes to stderr, so stdout stays valid JSON.
	var err error
	out := output.CaptureStdout(func() {
		err = GetDCI(newDCICommand(t, "get"), []string{testDCIUID}, true, "json")
	})
	require.NoError(t, err)

	var got []map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.Len(t, got, 1)
	assert.Equal(t, testDCIUID, got[0]["uid"])
	assert.Nil(t, got[0]["term"])
	assert.Nil(t, got[0]["auto_renew"])
	assert.Nil(t, got[0]["monthly_rate"])
	assert.Nil(t, got[0]["currency"])
}

func TestGetDCI_JSON(t *testing.T) {
	rate := 99.0
	mock := &MockSolutionService{
		GetSolutionResult: testDCI(),
		GetSolutionBillableResult: &megaport.SolutionBillable{
			ContractTermMonths: 12,
			AutoRenewTerm:      true,
			Price:              &megaport.SolutionPrice{Currency: "AUD", MonthlyRate: &rate},
		},
	}
	setupMock(t, mock)

	var err error
	out := output.CaptureOutput(func() {
		err = GetDCI(newDCICommand(t, "get"), []string{testDCIUID}, true, "json")
	})
	require.NoError(t, err)

	var got []map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	require.Len(t, got, 1)
	assert.Equal(t, testDCIUID, got[0]["uid"])
	assert.Equal(t, float64(123), got[0]["a_end_location_id"])
	assert.Equal(t, float64(456), got[0]["b_end_location_id"])
	assert.Equal(t, float64(12), got[0]["term"])
	assert.Equal(t, true, got[0]["auto_renew"])
	assert.Equal(t, float64(99), got[0]["monthly_rate"])
	assert.Contains(t, out, `"monthly_rate": 99.00`, "the rate must be a JSON number")
	assert.Equal(t, "AUD", got[0]["currency"])
	assert.Equal(t, "PO-1234", got[0]["service_level_reference"])
	assert.Equal(t, "port-a-uid", got[0]["a_end_port_uid"])
	assert.Equal(t, "port-b-uid", got[0]["b_end_port_uid"])
	assert.Equal(t, "vxc-uid", got[0]["vxc_uid"])
}

func TestGetDCIStatus(t *testing.T) {
	tests := []struct {
		name          string
		setupMock     func(*MockSolutionService)
		expectedError string
		expectedOut   []string
	}{
		{
			name:        "success",
			expectedOut: []string{testDCIUID, "Sydney to Melbourne", "LIVE", "DCI", "10000"},
		},
		{
			name: "API error",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = fmt.Errorf("not found")
			},
			expectedError: "failed to get DCI status: not found",
		},
		{
			name: "DCI not found names the dci list command",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = notFoundError()
			},
			expectedError: `DCI "` + testDCIUID + `" not found — run 'megaport-cli dci list' to see your DCIs`,
		},
		{
			name: "nil DCI names the dci list command",
			setupMock: func(m *MockSolutionService) {
				m.ForceNilGetSolution = true
			},
			expectedError: "no DCI found with UID: " + testDCIUID + " — run 'megaport-cli dci list' to see your DCIs",
		},
		{
			name: "Solution of another type names the dci list command",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult = &megaport.Solution{UID: testDCIUID, Type: "OTHER"}
			},
			expectedError: "is a OTHER, not a DCI — run 'megaport-cli dci list' to see your DCIs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionResult: testDCI()}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			setupMock(t, mock)

			var err error
			out := output.CaptureOutput(func() {
				err = GetDCIStatus(newDCICommand(t, "status"), []string{testDCIUID}, true, "table")
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.expectedOut {
				assert.Contains(t, out, want)
			}
			assert.Equal(t, 0, mock.BillableCallCounter, "status must not read the billable")
		})
	}
}

func TestDCICommands_LoginError(t *testing.T) {
	defer testutil.SetupLoginError(fmt.Errorf("invalid token"))()
	originalLogin := config.GetLoginFunc()
	defer config.SetLoginFunc(originalLogin)

	args := []string{testDCIUID}
	runs := map[string]func() error{
		"list":   func() error { return ListDCIs(newDCICommand(t, "list"), nil, true, "table") },
		"get":    func() error { return GetDCI(newDCICommand(t, "get"), args, true, "table") },
		"status": func() error { return GetDCIStatus(newDCICommand(t, "status"), args, true, "table") },
		"update": func() error {
			cmd := newDCICommand(t, "update")
			testutil.SetFlags(t, cmd, map[string]string{"name": "New Name"})
			return UpdateDCI(cmd, args, true)
		},
		"cancel": func() error { return CancelDCI(newDCICommand(t, "cancel"), args, true) },
		"lock":   func() error { return LockDCI(newDCICommand(t, "lock"), args, true) },
		"unlock": func() error { return UnlockDCI(newDCICommand(t, "unlock"), args, true) },
	}

	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			var err error
			output.CaptureOutput(func() {
				err = run()
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "invalid token")
		})
	}
}

func TestGetDCIHelper(t *testing.T) {
	tests := []struct {
		name          string
		solution      *megaport.Solution
		err           error
		expectedError string
	}{
		{name: "DCI", solution: &megaport.Solution{UID: testDCIUID, Type: megaport.SolutionTypeDCI}},
		{name: "API error", err: fmt.Errorf("not found"), expectedError: "not found"},
		{name: "nil Solution", expectedError: "no DCI found with UID: " + testDCIUID},
		{name: "other type", solution: &megaport.Solution{UID: testDCIUID, Type: "OTHER"}, expectedError: testDCIUID + " is a OTHER, not a DCI"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &megaport.Client{SolutionService: &MockSolutionService{
				GetSolutionResult:   tt.solution,
				GetSolutionErr:      tt.err,
				ForceNilGetSolution: tt.solution == nil,
			}}

			dci, err := getDCI(t.Context(), client, testDCIUID)
			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				if tt.err == nil {
					// A UID that is not a DCI of the company gets the list hint.
					assert.Contains(t, err.Error(), "megaport-cli dci list")
				}
				assert.Nil(t, dci)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testDCIUID, dci.UID)
		})
	}
}

// setupMock logs in with the given mock for the length of a test.
func setupMock(t *testing.T, mock *MockSolutionService) {
	t.Helper()
	t.Cleanup(testutil.SetupLogin(func(c *megaport.Client) {
		c.SolutionService = mock
	}))
}

// notFoundError returns the error the SDK gives for a 404 response.
func notFoundError() error {
	return &megaport.ErrorResponse{Response: &http.Response{StatusCode: http.StatusNotFound}}
}

func testDCI() *megaport.Solution {
	return &megaport.Solution{
		UID:                   testDCIUID,
		Type:                  megaport.SolutionTypeDCI,
		Name:                  "Sydney to Melbourne",
		Active:                true,
		ServiceLevelReference: "PO-1234",
		ProvisioningStatus:    megaport.SERVICE_LIVE,
		ALocationID:           123,
		BLocationID:           456,
		SpeedMbps:             10000,
		Members: []megaport.SolutionMember{
			{ServiceUID: "port-a-uid", Role: megaport.SolutionMemberRoleAEndPort},
			{ServiceUID: "port-b-uid", Role: megaport.SolutionMemberRoleBEndPort},
			{ServiceUID: "vxc-uid", Role: megaport.SolutionMemberRoleVXC},
		},
	}
}

func TestWrapDCIError(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		expectedText string
	}{
		{name: "404 gives the dci list hint", err: notFoundError(), expectedText: "megaport-cli dci list"},
		{
			name:         "403 gives the permission hint",
			err:          &megaport.ErrorResponse{Response: &http.Response{StatusCode: http.StatusForbidden}},
			expectedText: "permission denied",
		},
		{name: "other error is unchanged", err: fmt.Errorf("connection reset"), expectedText: "connection reset"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := wrapDCIError(testDCIUID, tt.err)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedText)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

// newWatchCommand returns the dci command with --watch, a short interval, and a
// short timeout, so the watch polls a few times and then stops.
func newWatchCommand(t *testing.T, name string) *cobra.Command {
	t.Helper()
	cmd := newDCICommand(t, name)
	// The root command adds --timeout in the CLI. The test root command does not.
	if cmd.Flags().Lookup("timeout") == nil {
		cmd.Flags().Duration("timeout", 0, "")
	}
	require.NoError(t, cmd.Flags().Set("watch", "true"))
	require.NoError(t, cmd.Flags().Set("interval", "20ms"))
	require.NoError(t, cmd.Flags().Set("timeout", "200ms"))
	return cmd
}

func TestDCIWatch(t *testing.T) {
	provisioning := testDCI()
	provisioning.ProvisioningStatus = megaport.SERVICE_CONFIGURED
	live := testDCI()

	run := map[string]func(cmd *cobra.Command, format string) error{
		"get": func(cmd *cobra.Command, format string) error {
			return GetDCI(cmd, []string{testDCIUID}, true, format)
		},
		"status": func(cmd *cobra.Command, format string) error {
			return GetDCIStatus(cmd, []string{testDCIUID}, true, format)
		},
	}

	for name, runCmd := range run {
		t.Run(name+" polls and shows the status change", func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionResults: []*megaport.Solution{provisioning, live}}
			setupMock(t, mock)

			var err error
			out := output.CaptureOutput(func() { err = runCmd(newWatchCommand(t, name), "json") })

			// The watch stops at the timeout.
			require.Error(t, err)
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assert.GreaterOrEqual(t, mock.GetSolutionCallCount, 2)
			assert.Contains(t, out, testDCIUID)
			assert.Contains(t, out, "Status changed: "+megaport.SERVICE_CONFIGURED+" → "+megaport.SERVICE_LIVE)
			if name == "get" {
				assert.Equal(t, testDCIUID, mock.CapturedBillableUID)
			} else {
				assert.Equal(t, 0, mock.BillableCallCounter, "status must not read the billable")
			}
		})

		t.Run(name+" poll error has the dci list hint", func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionErr: notFoundError()}
			setupMock(t, mock)

			// Use table output, because PrintError prints nothing for JSON output.
			out := output.CaptureOutput(func() { _ = runCmd(newWatchCommand(t, name), "table") })

			assert.Contains(t, out, "Failed to poll DCI "+testDCIUID)
			assert.Contains(t, out, "megaport-cli dci list")
		})

		t.Run(name+" other Solution type has the dci list hint", func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionResult: &megaport.Solution{UID: testDCIUID, Type: "OTHER"}}
			setupMock(t, mock)

			// Use table output, because PrintError prints nothing for JSON output.
			out := output.CaptureOutput(func() { _ = runCmd(newWatchCommand(t, name), "table") })

			assert.Contains(t, out, "is a OTHER, not a DCI")
			assert.Contains(t, out, "megaport-cli dci list")
		})
	}
}
