package dci

import (
	"errors"
	"net/http"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/output"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lockActions runs each lock test case once for lock and once for unlock.
var lockActions = []struct {
	name string
	lock bool
	run  func(*cobra.Command, []string, bool) error
}{
	{name: "lock", lock: true, run: LockDCI},
	{name: "unlock", lock: false, run: UnlockDCI},
}

// setLockErr sets the error of the SDK call that the action makes.
func setLockErr(m *MockSolutionService, lock bool, err error) {
	if lock {
		m.LockSolutionErr = err
		return
	}
	m.UnlockSolutionErr = err
}

func TestSetDCILock(t *testing.T) {
	tests := []struct {
		name          string
		setupMock     func(m *MockSolutionService, lock bool)
		expectedError func(lock bool) string
		expectedOut   func(lock bool) []string
		expectCall    bool
	}{
		{
			name:       "changes the lock state",
			expectCall: true,
			expectedOut: func(lock bool) []string {
				if lock {
					return []string{"DCI dci-uid-1 locked", "Locked: No → Yes"}
				}
				return []string{"DCI dci-uid-1 unlocked", "Locked: Yes → No"}
			},
		},
		{
			name: "makes no change when the DCI already has the state",
			setupMock: func(m *MockSolutionService, lock bool) {
				m.GetSolutionResults[0].Locked = lock
			},
			expectCall: false,
			expectedOut: func(lock bool) []string {
				if lock {
					return []string{"DCI dci-uid-1 is already locked"}
				}
				return []string{"DCI dci-uid-1 is already unlocked"}
			},
		},
		{
			name: "API refuses the change (400)",
			setupMock: func(m *MockSolutionService, lock bool) {
				setLockErr(m, lock, statusError(http.StatusBadRequest))
			},
			expectCall: true,
			expectedError: func(lock bool) string {
				if lock {
					return "to lock DCI: GET /test: 400"
				}
				return "to unlock DCI: GET /test: 400"
			},
		},
		{
			name: "API refuses the change (403)",
			setupMock: func(m *MockSolutionService, lock bool) {
				setLockErr(m, lock, statusError(http.StatusForbidden))
			},
			expectCall: true,
			expectedError: func(lock bool) string {
				if lock {
					return "to lock DCI: permission denied"
				}
				return "to unlock DCI: permission denied"
			},
		},
		{
			name: "DCI not found",
			setupMock: func(m *MockSolutionService, _ bool) {
				m.GetSolutionErrs = []error{notFoundError()}
			},
			expectedError: func(bool) string {
				return `DCI "dci-uid-1" not found — ` + dciListHint
			},
		},
		{
			name: "Solution is not a DCI",
			setupMock: func(m *MockSolutionService, _ bool) {
				m.GetSolutionResults[0].Type = "OTHER"
			},
			expectedError: func(bool) string {
				return `dci-uid-1 is a OTHER, not a DCI — ` + dciListHint
			},
		},
		{
			name: "second read fails",
			setupMock: func(m *MockSolutionService, _ bool) {
				m.GetSolutionErrs = []error{nil, errors.New("connection reset")}
			},
			expectCall: true,
			expectedOut: func(lock bool) []string {
				warning := "The DCI was changed, but the CLI failed to get its new details: connection reset"
				if lock {
					return []string{"DCI dci-uid-1 locked", warning}
				}
				return []string{"DCI dci-uid-1 unlocked", warning}
			},
		},
	}

	for _, action := range lockActions {
		for _, tt := range tests {
			t.Run(action.name+"/"+tt.name, func(t *testing.T) {
				original := testDCI()
				original.Locked = !action.lock
				updated := testDCI()
				updated.Locked = action.lock

				mock := &MockSolutionService{GetSolutionResults: []*megaport.Solution{original, updated}}
				if tt.setupMock != nil {
					tt.setupMock(mock, action.lock)
				}
				setupMock(t, mock)

				var err error
				out := output.CaptureOutput(func() {
					err = action.run(newDCICommand(t, action.name), []string{testDCIUID}, true)
				})

				if tt.expectedError != nil {
					want := tt.expectedError(action.lock)
					require.Error(t, err)
					assert.Contains(t, err.Error(), want)
					assert.Contains(t, out, want)
				} else {
					require.NoError(t, err)
				}
				if tt.expectedOut != nil {
					for _, want := range tt.expectedOut(action.lock) {
						assert.Contains(t, out, want)
					}
				}

				if !tt.expectCall {
					assert.Equal(t, 0, mock.MutationCallCount)
					assert.Equal(t, 1, mock.GetSolutionCallCount)
					return
				}
				assert.Equal(t, 1, mock.MutationCallCount)
				if action.lock {
					assert.Equal(t, testDCIUID, mock.CapturedLockUID)
				} else {
					assert.Equal(t, testDCIUID, mock.CapturedUnlockUID)
				}
			})
		}
	}
}
