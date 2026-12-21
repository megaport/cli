package dci

import (
	"errors"
	"fmt"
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

	plainQuestion := "Are you sure you want to cancel DCI " + testDCIUID + "?"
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
			expectedQuestion: plainQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "no amount and no days left means no fee",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesResult = &megaport.SolutionCancellationCharges{}
			},
			expectedOut:      []string{"No early termination fee applies", "DCI cancelled"},
			expectedQuestion: plainQuestion,
			expectCancel:     true,
			expectFeeRead:    true,
		},
		{
			name:    "fee read fails, the user can still confirm",
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.CancellationChargesErr = fmt.Errorf("service unavailable")
			},
			expectedOut:      []string{"Could not get the early termination fee: service unavailable", "can charge an early termination fee", "DCI cancelled"},
			expectedQuestion: plainQuestion,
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
			name:          "reason without the required comment",
			flags:         map[string]string{"force": "true", "cancellation-reason": "PRICING"},
			expectedError: "is required with the reason PRICING",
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
			name:  "API error",
			flags: map[string]string{"force": "true"},
			setupMock: func(m *MockSolutionService) {
				m.CancelSolutionErr = fmt.Errorf("DCI is locked")
			},
			expectedError: "DCI is locked",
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

// TestCancelDCI_ShortForceFlag checks that -f skips the fee read and the confirmation.
func TestCancelDCI_ShortForceFlag(t *testing.T) {
	mock := &MockSolutionService{GetSolutionResult: testDCI()}
	setupMock(t, mock)

	cmd := newDCICommand(t, "cancel")
	require.NoError(t, cmd.ParseFlags([]string{"-f"}))

	var err error
	out := output.CaptureOutput(func() {
		err = CancelDCI(cmd, []string{testDCIUID}, true)
	})

	require.NoError(t, err)
	assert.Contains(t, out, "DCI cancelled")
	assert.Equal(t, 0, mock.CancellationChargesCallCount)
	require.NotNil(t, mock.CapturedCancelRequest)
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
	end := megaport.Time{Time: time.Date(2027, time.May, 1, 0, 0, 0, 0, time.UTC)}

	assert.Equal(t, "Early termination fee: 10.00 USD",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{}, "10.00 USD"))
	assert.Equal(t, "Early termination fee: 10.00 USD. The term has 30 days left",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{RemainingDays: 30}, "10.00 USD"))
	assert.Equal(t, "Early termination fee: 10.00 USD. The term has 30 days left and ends on 2027-05-01",
		dciCancellationFeeDetail(&megaport.SolutionCancellationCharges{RemainingDays: 30, ContractEndsAt: &end}, "10.00 USD"))
}
