package dci

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestResolveDCIUpdate checks which input mode `dci update` uses for each flag
// combination. A nil wantName or wantReference means that the field is not set.
// TestUpdateDCI_NoInputThroughRootCommand covers a call with no input.
func TestResolveDCIUpdate(t *testing.T) {
	str := func(s string) *string { return &s }

	jsonFile := filepath.Join(t.TempDir(), "update.json")
	require.NoError(t, os.WriteFile(jsonFile, []byte(`{"name":"from file"}`), 0o600))

	tests := []struct {
		name          string
		flags         map[string]string
		wantName      *string
		wantReference *string
		wantErr       error
	}{
		{name: "JSON string", flags: map[string]string{"json": `{"name":"a"}`}, wantName: str("a")},
		{name: "JSON file", flags: map[string]string{"json-file": jsonFile}, wantName: str("from file")},
		{name: "name flag", flags: map[string]string{"name": "a"}, wantName: str("a")},
		{name: "reference flag", flags: map[string]string{"service-level-reference": "PO-1"}, wantReference: str("PO-1")},
		{name: "an empty reference flag is flag input", flags: map[string]string{"service-level-reference": ""}, wantReference: str("")},
		{name: "JSON is used before flags", flags: map[string]string{"json": `{"name":"a"}`, "name": "b"}, wantName: str("a")},
		{name: "an empty JSON string is not JSON input", flags: map[string]string{"json": "", "name": "b"}, wantName: str("b")},
		{name: "interactive with a flag", flags: map[string]string{"interactive": "true", "name": "a"}, wantErr: utils.ErrInteractiveConflict},
		{name: "interactive with JSON", flags: map[string]string{"interactive": "true", "json": `{"name":"a"}`}, wantErr: utils.ErrInteractiveConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newDCICommand(t, "update")
			testutil.SetFlags(t, cmd, tt.flags)

			var update *dciUpdate
			var err error
			output.CaptureOutput(func() {
				update, err = resolveDCIUpdate(cmd, true)
			})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assertUsageError(t, err)
				assert.Nil(t, update)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, update)
			assert.Equal(t, tt.wantName, update.Name)
			assert.Equal(t, tt.wantReference, update.ServiceLevelReference)
		})
	}
}

// TestUpdateDCI_NoInputThroughRootCommand runs `dci update` through the root
// command, as a user does. The pre-run check of the command refuses a call with
// no input before UpdateDCI runs, so this is the error that the user sees.
func TestUpdateDCI_NoInputThroughRootCommand(t *testing.T) {
	const wantErr = "at least one of these flags must be set: name, service-level-reference"

	tests := []struct {
		name string
		args []string
	}{
		{name: "no flags", args: []string{"dci", "update", testDCIUID}},
		{name: "an empty JSON string alone", args: []string{"dci", "update", testDCIUID, "--json", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionResult: testDCI()}
			setupMock(t, mock)

			root := &cobra.Command{Use: "megaport-cli"}
			AddCommandsTo(root)
			root.SetArgs(tt.args)

			var err error
			output.CaptureOutput(func() {
				err = root.Execute()
			})

			require.Error(t, err)
			assert.Contains(t, err.Error(), wantErr)
			assertUsageError(t, err)
			assert.Equal(t, 0, mock.GetSolutionCallCount)
			assert.Nil(t, mock.CapturedUpdateRequest)
		})
	}
}

func TestUpdateDCI(t *testing.T) {
	tests := []struct {
		name          string
		flags         map[string]string
		setupMock     func(*MockSolutionService)
		expectedError string
		expectedOut   []string
		unexpectedOut []string
		expectUpdate  bool
		expectNoRead  bool
		wantName      string
		wantReference string
	}{
		{
			name:          "name only keeps the current reference",
			flags:         map[string]string{"name": "New Name"},
			expectedOut:   []string{"DCI updated", "Name: Sydney to Melbourne → New Name"},
			unexpectedOut: []string{"Service Level Reference:"},
			expectUpdate:  true,
			wantName:      "New Name",
			wantReference: "PO-1234",
		},
		{
			name:          "reference only keeps the current name",
			flags:         map[string]string{"service-level-reference": "PO-5678"},
			expectedOut:   []string{"DCI updated", "Service Level Reference: PO-1234 → PO-5678"},
			unexpectedOut: []string{"Name:"},
			expectUpdate:  true,
			wantName:      "Sydney to Melbourne",
			wantReference: "PO-5678",
		},
		{
			name:          "an empty reference clears it",
			flags:         map[string]string{"service-level-reference": ""},
			expectedOut:   []string{"DCI updated", "Service Level Reference: PO-1234 → (none)"},
			unexpectedOut: []string{"Name:"},
			expectUpdate:  true,
			wantName:      "Sydney to Melbourne",
			wantReference: "",
		},
		{
			name:          "a reference of only spaces clears it",
			flags:         map[string]string{"service-level-reference": "  "},
			expectedOut:   []string{"DCI updated", "Service Level Reference: PO-1234 → (none)"},
			unexpectedOut: []string{"Name:"},
			expectUpdate:  true,
			wantName:      "Sydney to Melbourne",
			wantReference: "",
		},
		{
			name:          "flag values are trimmed",
			flags:         map[string]string{"name": "  New Name  ", "service-level-reference": "  PO-5678  "},
			expectedOut:   []string{"DCI updated", "Name: Sydney to Melbourne → New Name", "Service Level Reference: PO-1234 → PO-5678"},
			expectUpdate:  true,
			wantName:      "New Name",
			wantReference: "PO-5678",
		},
		{
			name:          "JSON values are trimmed",
			flags:         map[string]string{"json": `{"name":"  JSON Name  ","serviceLevelReference":"  PO-J  "}`},
			expectedOut:   []string{"DCI updated", "Name: Sydney to Melbourne → JSON Name", "Service Level Reference: PO-1234 → PO-J"},
			expectUpdate:  true,
			wantName:      "JSON Name",
			wantReference: "PO-J",
		},
		{
			name:  "DCI not found",
			flags: map[string]string{"name": "New Name"},
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = notFoundError()
			},
			expectedError: dciListHint,
		},
		{
			name:          "JSON input",
			flags:         map[string]string{"json": `{"name":"JSON Name","serviceLevelReference":"PO-J"}`},
			expectedOut:   []string{"DCI updated", "Name: Sydney to Melbourne → JSON Name", "Service Level Reference: PO-1234 → PO-J"},
			expectUpdate:  true,
			wantName:      "JSON Name",
			wantReference: "PO-J",
		},
		{
			name:          "JSON with only a name keeps the current reference",
			flags:         map[string]string{"json": `{"name":"Only Name"}`},
			expectedOut:   []string{"DCI updated", "Name: Sydney to Melbourne → Only Name"},
			unexpectedOut: []string{"Service Level Reference:"},
			expectUpdate:  true,
			wantName:      "Only Name",
			wantReference: "PO-1234",
		},
		{
			name:          "JSON with an empty reference clears it",
			flags:         map[string]string{"json": `{"serviceLevelReference":""}`},
			expectedOut:   []string{"DCI updated", "Service Level Reference: PO-1234 → (none)"},
			unexpectedOut: []string{"Name:"},
			expectUpdate:  true,
			wantName:      "Sydney to Melbourne",
			wantReference: "",
		},
		{
			name:          "JSON with an unknown field",
			flags:         map[string]string{"json": `{"title":"Unknown field"}`},
			expectedError: "failed to parse JSON",
			expectNoRead:  true,
		},
		{
			name:          "empty name",
			flags:         map[string]string{"name": "  "},
			expectedError: "DCI name",
			expectNoRead:  true,
		},
		{
			name:          "reference too long",
			flags:         map[string]string{"service-level-reference": strings.Repeat("a", validation.MaxDCIServiceLevelReferenceLength+1)},
			expectedError: "service level reference",
			expectNoRead:  true,
		},
		{
			name:  "Solution of another type is not updated",
			flags: map[string]string{"name": "New Name"},
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResults = []*megaport.Solution{{UID: testDCIUID, Type: "OTHER"}}
			},
			expectedError: "not a DCI",
		},
		{
			name:  "API error",
			flags: map[string]string{"name": "New Name"},
			setupMock: func(m *MockSolutionService) {
				m.UpdateSolutionErr = fmt.Errorf("DCI is locked")
			},
			expectedError: "DCI is locked",
			expectUpdate:  true,
			wantName:      "New Name",
			wantReference: "PO-1234",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The second read returns what the API stores after the update.
			updated := testDCI()
			updated.Name = tt.wantName
			updated.ServiceLevelReference = tt.wantReference

			mock := &MockSolutionService{GetSolutionResults: []*megaport.Solution{testDCI(), updated}}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			setupMock(t, mock)

			cmd := newDCICommand(t, "update")
			testutil.SetFlags(t, cmd, tt.flags)

			var err error
			out := output.CaptureOutput(func() {
				err = UpdateDCI(cmd, []string{testDCIUID}, true)
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				// The command must also print the error for the user.
				assert.Contains(t, out, tt.expectedError)
			} else {
				require.NoError(t, err)
				for _, want := range tt.expectedOut {
					assert.Contains(t, out, want)
				}
				for _, unwanted := range tt.unexpectedOut {
					assert.NotContains(t, out, unwanted)
				}
			}

			// Invalid input must fail before the command calls the API.
			if tt.expectNoRead {
				assert.Equal(t, 0, mock.GetSolutionCallCount)
			}

			if !tt.expectUpdate {
				assert.Nil(t, mock.CapturedUpdateRequest)
				return
			}
			require.NotNil(t, mock.CapturedUpdateRequest)
			assert.Equal(t, testDCIUID, mock.CapturedUpdateRequest.SolutionUID)
			assert.Equal(t, tt.wantName, mock.CapturedUpdateRequest.Name)
			assert.Equal(t, tt.wantReference, mock.CapturedUpdateRequest.ServiceLevelReference)
		})
	}
}

func TestUpdateDCI_Interactive(t *testing.T) {
	setMockPrompt(t, "", "PO-NEW")

	mock := &MockSolutionService{GetSolutionResult: testDCI()}
	setupMock(t, mock)

	cmd := newDCICommand(t, "update")
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true"})

	var err error
	output.CaptureOutput(func() {
		err = UpdateDCI(cmd, []string{testDCIUID}, true)
	})

	require.NoError(t, err)
	require.NotNil(t, mock.CapturedUpdateRequest)
	assert.Equal(t, "Sydney to Melbourne", mock.CapturedUpdateRequest.Name)
	assert.Equal(t, "PO-NEW", mock.CapturedUpdateRequest.ServiceLevelReference)
}

// The interactive mode cannot clear the reference, so two empty answers change
// no field.
func TestUpdateDCI_InteractiveNoFields(t *testing.T) {
	setMockPrompt(t, "", "")

	mock := &MockSolutionService{GetSolutionResult: testDCI()}
	setupMock(t, mock)

	cmd := newDCICommand(t, "update")
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true"})

	var err error
	out := output.CaptureOutput(func() {
		err = UpdateDCI(cmd, []string{testDCIUID}, true)
	})

	require.ErrorIs(t, err, errNoDCIUpdateField)
	assertUsageError(t, err)
	assert.Contains(t, out, errNoDCIUpdateField.Error())
	assert.Equal(t, 0, mock.GetSolutionCallCount)
	assert.Nil(t, mock.CapturedUpdateRequest)
}

func TestUpdateDCI_InteractiveConflictsWithFlags(t *testing.T) {
	mock := &MockSolutionService{}
	setupMock(t, mock)

	cmd := newDCICommand(t, "update")
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true", "name": "New Name"})

	var err error
	out := output.CaptureOutput(func() {
		err = UpdateDCI(cmd, []string{testDCIUID}, true)
	})

	require.ErrorIs(t, err, utils.ErrInteractiveConflict)
	assertUsageError(t, err)
	assert.Contains(t, out, utils.ErrInteractiveConflict.Error())
	assert.Equal(t, 0, mock.GetSolutionCallCount)
	assert.Nil(t, mock.CapturedUpdateRequest)
}

// A failed read after the update is not an error: the update is already made.
func TestUpdateDCI_ReadAfterUpdateFails(t *testing.T) {
	mock := &MockSolutionService{
		GetSolutionResult: testDCI(),
		GetSolutionErrs:   []error{nil, fmt.Errorf("read failed")},
	}
	setupMock(t, mock)

	cmd := newDCICommand(t, "update")
	testutil.SetFlags(t, cmd, map[string]string{"name": "New Name"})

	var err error
	out := output.CaptureOutput(func() {
		err = UpdateDCI(cmd, []string{testDCIUID}, true)
	})

	require.NoError(t, err)
	assert.Contains(t, out, "DCI updated")
	assert.Contains(t, out, "failed to get its new details")
	assert.Equal(t, 2, mock.GetSolutionCallCount)
	require.NotNil(t, mock.CapturedUpdateRequest)
}
