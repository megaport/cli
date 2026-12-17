package dci

import (
	"fmt"
	"strings"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/megaport/megaport-cli/internal/utils"
	"github.com/megaport/megaport-cli/internal/validation"
	megaport "github.com/megaport/megaportgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectUpdateInputMode(t *testing.T) {
	tests := []struct {
		name    string
		flags   map[string]string
		want    updateInputMode
		wantErr error
	}{
		{name: "JSON string", flags: map[string]string{"json": `{"name":"a"}`}, want: inputModeJSON},
		{name: "JSON file", flags: map[string]string{"json-file": "./update.json"}, want: inputModeJSON},
		{name: "name flag", flags: map[string]string{"name": "a"}, want: inputModeFlags},
		{name: "reference flag", flags: map[string]string{"service-level-reference": "PO-1"}, want: inputModeFlags},
		{name: "an empty reference flag is flag input", flags: map[string]string{"service-level-reference": ""}, want: inputModeFlags},
		{name: "interactive", flags: map[string]string{"interactive": "true"}, want: inputModeInteractive},
		{name: "JSON is used before flags", flags: map[string]string{"json": `{"name":"a"}`, "name": "b"}, want: inputModeJSON},
		{name: "an empty JSON string is not JSON input", flags: map[string]string{"json": "", "name": "b"}, want: inputModeFlags},
		{name: "interactive with a flag", flags: map[string]string{"interactive": "true", "name": "a"}, want: inputModeNone, wantErr: utils.ErrInteractiveConflict},
		{name: "interactive with JSON", flags: map[string]string{"interactive": "true", "json": `{"name":"a"}`}, want: inputModeNone, wantErr: utils.ErrInteractiveConflict},
		{name: "an empty JSON string alone is no input", flags: map[string]string{"json": ""}, want: inputModeNone, wantErr: errNoDCIUpdateField},
		{name: "no input", flags: map[string]string{}, want: inputModeNone, wantErr: errNoDCIUpdateField},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newDCICommand(t, "update")
			testutil.SetFlags(t, cmd, tt.flags)

			mode, err := selectUpdateInputMode(cmd)

			assert.Equal(t, tt.want, mode)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			assertUsageError(t, err)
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
			name:          "a reference of only spaces is sent, and the API clears it",
			flags:         map[string]string{"service-level-reference": "  "},
			expectedOut:   []string{"DCI updated", "Service Level Reference: PO-1234 → (none)"},
			unexpectedOut: []string{"Name:"},
			expectUpdate:  true,
			wantName:      "Sydney to Melbourne",
			wantReference: "  ",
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
			name:          "no input",
			flags:         map[string]string{},
			expectedError: "at least one field must be updated",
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
			// The second read returns what the API stores after the update. The
			// API clears a reference of only spaces.
			updated := testDCI()
			updated.Name = tt.wantName
			updated.ServiceLevelReference = strings.TrimSpace(tt.wantReference)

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
