package dci

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testCharges(total float64, remainingDays int) *megaport.SolutionCancellationCharges {
	end := megaport.Time{Time: time.Date(2027, time.May, 1, 0, 0, 0, 0, time.UTC)}
	return &megaport.SolutionCancellationCharges{
		ContractEndsAt: &end,
		RemainingDays:  remainingDays,
		Currency:       "USD",
		Total:          &total,
	}
}

func TestCancelDCI(t *testing.T) {
	originalConfirm := utils.GetConfirmPrompt()
	defer utils.SetConfirmPrompt(originalConfirm)

	plainQuestion := "Are you sure you want to cancel DCI " + testDCIUID + "? This cancels"
	// The question must carry the fee caveat, because the quiet mode hides the warnings.
	unknownFeeQuestion := "The early termination fee is not known, and the cancellation can charge a fee"
	feeQuestion := "pay the early termination fee of 35984.22 USD"

	tests := []struct {
		name          string
		flags         map[string]string
		confirm       bool
		setupMock     func(*MockSolutionService)
		expectedError string
		expectedOut   []string
		// expectedQuestion is text that the confirmation must contain. Empty means no confirmation.
		expectedQuestion string
		expectCancel     bool
		expectFeeRead    bool
		wantReason       string
		wantComment      string
		usageError       bool
		userCancelled    bool
	}{
		{
			name:         "force cancels without the fee read and the prompt",
			flags:        map[string]string{"force": "true"},
			expectedOut:  []string{"DCI cancelled"},
			expectCancel: true,
		},
		{
			name:    "fee is shown and confirmed",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = testCharges(35984.22, 320)
			},
			expectedOut:      []string{"Early termination fee: 35984.22 USD. The term has 320 days left and ends on 2027-05-01", "DCI cancelled"},
			expectedQuestion: feeQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "user declines the fee",
			confirm: false,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = testCharges(35984.22, 320)
			},
			expectedError:    "cancelled by user",
			expectedOut:      []string{"The DCI was not cancelled"},
			expectedQuestion: feeQuestion,
			expectFeeRead:    true,
			userCancelled:    true,
		},
		{
			name:    "no fee is due",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = testCharges(0, 0)
			},
			expectedOut:      []string{"No early termination fee applies", "DCI cancelled"},
			expectedQuestion: plainQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "company cannot see pricing",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = &megaport.SolutionCancellationCharges{RemainingDays: 320}
			},
			expectedOut:      []string{"Your company cannot see pricing", "DCI cancelled"},
			expectedQuestion: unknownFeeQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "fee read fails, the user can still confirm",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesErr = fmt.Errorf("service unavailable")
			},
			expectedOut:      []string{"Could not get the early termination fee: service unavailable", "DCI cancelled"},
			expectedQuestion: unknownFeeQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "an earlier cancellation charged the fee but did not finish",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesErr = statusError(http.StatusConflict)
			},
			expectedOut:      []string{"charged its early termination fee but did not finish", "DCI cancelled"},
			expectedQuestion: "Do you want to finish the cancellation?",
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "user declines without a fee",
			confirm: false,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = testCharges(0, 0)
			},
			expectedError:    "cancelled by user",
			expectedQuestion: plainQuestion,
			expectFeeRead:    true,
			userCancelled:    true,
		},
		{
			name:         "reason and comment reach the API",
			flags:        map[string]string{"force": "true", "cancellation-reason": "PROJECT_ENDED", "cancellation-comment": "Migration complete"},
			expectedOut:  []string{"DCI cancelled"},
			expectCancel: true,
			wantReason:   "PROJECT_ENDED",
			wantComment:  "Migration complete",
		},
		{
			name:          "invalid reason",
			flags:         map[string]string{"force": "true", "cancellation-reason": "BORED"},
			expectedError: "cancellation reason",
			usageError:    true,
		},
		{
			name: "Solution of another type is not cancelled",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult = &megaport.Solution{UID: testDCIUID, Type: "OTHER"}
			},
			expectedError: "not a DCI",
		},
		{
			name: "DCI not found",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = notFoundError()
			},
			expectedError: dciListHint,
		},
		{
			name: "DCI that is already cancelled",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult.Active = false
			},
			expectedError: "is already cancelled",
		},
		{
			name: "locked DCI",
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult.Locked = true
			},
			expectedError: "is locked",
		},
		{
			name:  "locked DCI with force",
			flags: map[string]string{"force": "true"},
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult.Locked = true
			},
			expectedError: "is locked",
		},
		{
			name:  "API error",
			flags: map[string]string{"force": "true"},
			setupMock: func(m *MockSolutionService) {
				m.CancelSolutionErr = fmt.Errorf("internal error")
			},
			expectedError: "internal error",
			expectCancel:  true,
		},
		{
			name:  "API cannot complete the cancel",
			flags: map[string]string{"force": "true"},
			setupMock: func(m *MockSolutionService) {
				m.CancelSolutionErr = statusError(http.StatusConflict)
			},
			expectedError: "run the command again to finish it",
			expectCancel:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{GetSolutionResult: testDCI()}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			setupMock(t, mock)
			var questions []string
			utils.SetConfirmPrompt(func(question string, _ bool) bool {
				questions = append(questions, question)
				return tt.confirm
			})

			cmd := newDCICommand(t, "cancel")
			testutil.SetFlags(t, cmd, tt.flags)

			var err error
			out := output.CaptureOutput(func() {
				err = CancelDCI(cmd, []string{testDCIUID}, true)
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
			}
			for _, want := range tt.expectedOut {
				assert.Contains(t, out, want)
			}

			var cliErr *exitcodes.CLIError
			if tt.usageError {
				require.True(t, errors.As(err, &cliErr))
				assert.Equal(t, exitcodes.Usage, cliErr.Code)
				// The command must also print the error for the user.
				assert.Contains(t, out, tt.expectedError)
				assert.Equal(t, 0, mock.GetSolutionCallCount, "a usage error must come before any API call")
			}
			if tt.userCancelled {
				require.True(t, errors.As(err, &cliErr))
				assert.Equal(t, exitcodes.Cancelled, cliErr.Code)
			}

			if tt.expectedQuestion == "" {
				assert.Empty(t, questions, "confirmation")
			} else {
				require.Len(t, questions, 1)
				assert.Contains(t, questions[0], tt.expectedQuestion)
			}
			assert.Equal(t, tt.expectFeeRead, mock.CancellationChargesCallCount == 1, "fee read")

			if !tt.expectCancel {
				assert.Nil(t, mock.CapturedCancelRequest)
				return
			}
			require.NotNil(t, mock.CapturedCancelRequest)
			assert.Equal(t, testDCIUID, mock.CapturedCancelRequest.SolutionUID)
			assert.Equal(t, tt.wantReason, mock.CapturedCancelRequest.CancellationReason)
			assert.Equal(t, tt.wantComment, mock.CapturedCancelRequest.CancellationComment)
		})
	}
}

// The timeout of the cancellation starts after the confirmation, so the time
// that the user takes at the confirmation does not count against it.
func TestCancelDCI_PromptTimeDoesNotCountAgainstTimeout(t *testing.T) {
	originalConfirm := utils.GetConfirmPrompt()
	defer utils.SetConfirmPrompt(originalConfirm)

	const timeout = 200 * time.Millisecond
	utils.SetConfirmPrompt(func(string, bool) bool {
		time.Sleep(timeout + 50*time.Millisecond)
		return true
	})

	mock := &deadlineSolutionService{MockSolutionService: MockSolutionService{
		GetSolutionResult:         testDCI(),
		CancellationChargesResult: testCharges(0, 0),
	}}
	t.Cleanup(testutil.SetupLogin(func(c *megaport.Client) {
		c.SolutionService = mock
	}))

	cmd := newDCICommand(t, "cancel")
	addTimeoutFlag(cmd)
	testutil.SetFlags(t, cmd, map[string]string{"timeout": timeout.String()})

	var err error
	output.CaptureOutput(func() {
		err = CancelDCI(cmd, []string{testDCIUID}, true)
	})

	require.NoError(t, err)
	require.NoError(t, mock.ctxErr, "the context of the cancel call must not be at its end")
	assert.Greater(t, mock.remaining, timeout/2, "the cancel call gets a new timeout after the confirmation")
}

func TestDCICancellationFee(t *testing.T) {
	amount := func(v float64) *float64 { return &v }

	tests := []struct {
		name      string
		charges   *megaport.SolutionCancellationCharges
		wantFee   string
		wantKnown bool
	}{
		{name: "no charges", charges: nil},
		{name: "fee with a currency", charges: &megaport.SolutionCancellationCharges{Total: amount(1234.5), Currency: "AUD", RemainingDays: 10}, wantFee: "1234.50 AUD", wantKnown: true},
		{name: "fee without a currency", charges: &megaport.SolutionCancellationCharges{Total: amount(10), RemainingDays: 10}, wantFee: "10.00", wantKnown: true},
		{name: "zero fee", charges: &megaport.SolutionCancellationCharges{Total: amount(0), Currency: "USD"}, wantKnown: true},
		{name: "no amount while days remain", charges: &megaport.SolutionCancellationCharges{RemainingDays: 5}},
		{name: "no amount and no days left", charges: &megaport.SolutionCancellationCharges{}, wantKnown: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fee, known := dciCancellationFee(tt.charges)
			assert.Equal(t, tt.wantFee, fee)
			assert.Equal(t, tt.wantKnown, known)
		})
	}
}

func TestDCICancellationFeeDetail(t *testing.T) {
	end := *testCharges(0, 0).ContractEndsAt

	assert.Equal(t, "Early termination fee: 10.00 USD",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{}, "10.00 USD"))
	assert.Equal(t, "Early termination fee: 10.00 USD. The term has 30 days left",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{RemainingDays: 30}, "10.00 USD"))
	assert.Equal(t, "Early termination fee: 10.00 USD. The term has 30 days left and ends on 2027-05-01",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{RemainingDays: 30, ContractEndsAt: &end}, "10.00 USD"))
}
