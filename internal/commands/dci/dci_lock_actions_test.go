package dci

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"syscall"
	"testing"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/utils"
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

// TestSetDCILock_ExitCode runs `dci lock` and `dci unlock` through the root
// command, so the exit code comes from the same classification as in the CLI.
// A failed lock or unlock must exit with the API code, and a missing permission
// with the authentication code.
func TestSetDCILock_ExitCode(t *testing.T) {
	tests := []struct {
		name     string
		lockErr  error
		wantCode int
	}{
		{name: "the API refuses the change", lockErr: statusError(http.StatusBadRequest), wantCode: exitcodes.API},
		{name: "the call times out", lockErr: context.DeadlineExceeded, wantCode: exitcodes.API},
		{name: "the user has no permission", lockErr: statusError(http.StatusForbidden), wantCode: exitcodes.Authentication},
	}

	for _, action := range lockActions {
		for _, tt := range tests {
			t.Run(action.name+"/"+tt.name, func(t *testing.T) {
				original := testDCI()
				original.Locked = !action.lock

				mock := &MockSolutionService{GetSolutionResult: original}
				setLockErr(mock, action.lock, tt.lockErr)
				setupMock(t, mock)

				root := &cobra.Command{Use: "megaport-cli", SilenceUsage: true, SilenceErrors: true}
				root.PersistentFlags().StringP("output", "o", "table", "")
				AddCommandsTo(root)
				root.SetArgs([]string{"dci", action.name, testDCIUID})

				var err error
				output.CaptureOutput(func() { err = root.Execute() })

				var cliErr *exitcodes.CLIError
				require.ErrorAs(t, err, &cliErr)
				assert.Equal(t, tt.wantCode, cliErr.Code)
				assert.Equal(t, 1, mock.MutationCallCount)
			})
		}
	}
}

// TestSetDCILock_Retry checks that the lock call uses the default retry, which
// sends the call again after a server error. The order-once retry does not.
func TestSetDCILock_Retry(t *testing.T) {
	originalMaxRetries, originalNoRetry := utils.MaxRetries, utils.NoRetry
	utils.MaxRetries, utils.NoRetry = 1, false
	defer func() { utils.MaxRetries, utils.NoRetry = originalMaxRetries, originalNoRetry }()

	for _, action := range lockActions {
		t.Run(action.name, func(t *testing.T) {
			original := testDCI()
			original.Locked = !action.lock

			lockErr := statusError(http.StatusServiceUnavailable)
			mock := &MockSolutionService{GetSolutionResult: original}
			setLockErr(mock, action.lock, lockErr)
			setupMock(t, mock)

			var err error
			output.CaptureOutput(func() {
				err = action.run(newDCICommand(t, action.name), []string{testDCIUID}, true)
			})

			require.ErrorIs(t, err, lockErr)
			assert.Equal(t, 2, mock.MutationCallCount, "the call is sent once and retried once")
		})
	}
}

func TestSetDCILock_UnknownResult(t *testing.T) {
	// With retries off, a server error is sent once and the test has no backoff.
	originalNoRetry := utils.NoRetry
	utils.NoRetry = true
	defer func() { utils.NoRetry = originalNoRetry }()

	tests := []struct {
		name        string
		lockErr     error
		wantUnknown bool
	}{
		{name: "timeout", lockErr: context.DeadlineExceeded, wantUnknown: true},
		{name: "gateway timeout", lockErr: statusError(http.StatusGatewayTimeout), wantUnknown: true},
		{name: "server error", lockErr: statusError(http.StatusInternalServerError), wantUnknown: true},
		{name: "connection reset", lockErr: &url.Error{Op: "Post", Err: syscall.ECONNRESET}, wantUnknown: true},
		{name: "API refusal", lockErr: statusError(http.StatusBadRequest)},
		{name: "connection refused", lockErr: &url.Error{Op: "Post", Err: syscall.ECONNREFUSED}},
	}

	for _, action := range lockActions {
		state := "unlocked"
		if action.lock {
			state = "locked"
		}
		unknown := "the result is not known, and the DCI is possibly " + state

		for _, tt := range tests {
			t.Run(action.name+"/"+tt.name, func(t *testing.T) {
				original := testDCI()
				original.Locked = !action.lock

				mock := &MockSolutionService{GetSolutionResult: original}
				setLockErr(mock, action.lock, tt.lockErr)
				setupMock(t, mock)

				var err error
				out := output.CaptureOutput(func() {
					err = action.run(newDCICommand(t, action.name), []string{testDCIUID}, true)
				})

				require.Error(t, err)
				require.ErrorIs(t, err, tt.lockErr)
				assert.Equal(t, 1, mock.MutationCallCount)
				if !tt.wantUnknown {
					assert.NotContains(t, err.Error(), unknown)
					return
				}
				assert.Contains(t, err.Error(), unknown)
				assert.Contains(t, out, "Run 'megaport-cli dci "+action.name+" "+testDCIUID+"' again")
			})
		}
	}
}
