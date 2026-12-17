package dci

import (
	"context"

	megaport "github.com/megaport/megaportgo"
)

// MockSolutionService is a mock of megaport.SolutionService for tests.
type MockSolutionService struct {
	BuyDCIResult       *megaport.BuyDCIResponse
	BuyDCIErr          error
	CapturedBuyRequest *megaport.BuyDCIRequest

	ListSolutionsResult  []*megaport.SolutionSummary
	ListSolutionsErr     error
	CapturedListRequest  *megaport.ListSolutionsRequest
	GetSolutionResult    *megaport.Solution
	GetSolutionErr       error
	ForceNilGetSolution  bool
	GetSolutionCallCount int
	// GetSolutionResults, when set, gives the result of each GetSolution call
	// in order. The last entry is used for every later call.
	GetSolutionResults []*megaport.Solution
	// GetSolutionErrs, when set, gives the error of each of the first
	// GetSolution calls in order. A nil entry and the later calls use the
	// other fields.
	GetSolutionErrs []error

	GetSolutionBillableResult *megaport.SolutionBillable
	GetSolutionBillableErr    error

	UpdateSolutionErr     error
	CapturedUpdateRequest *megaport.UpdateSolutionRequest

	CancellationChargesResult    *megaport.SolutionCancellationCharges
	CancellationChargesErr       error
	CancellationChargesCallCount int

	CancelSolutionErr     error
	CapturedCancelRequest *megaport.CancelSolutionRequest

	LockSolutionErr     error
	CapturedLockUID     string
	UnlockSolutionErr   error
	CapturedUnlockUID   string
	MutationCallCount   int
	BillableCallCounter int
	CapturedBillableUID string
}

var _ megaport.SolutionService = (*MockSolutionService)(nil)

func (m *MockSolutionService) BuyDCI(_ context.Context, req *megaport.BuyDCIRequest) (*megaport.BuyDCIResponse, error) {
	m.CapturedBuyRequest = req
	m.MutationCallCount++
	if m.BuyDCIErr != nil {
		return nil, m.BuyDCIErr
	}
	return m.BuyDCIResult, nil
}

func (m *MockSolutionService) ListSolutions(_ context.Context, req *megaport.ListSolutionsRequest) ([]*megaport.SolutionSummary, error) {
	m.CapturedListRequest = req
	if m.ListSolutionsErr != nil {
		return nil, m.ListSolutionsErr
	}
	return m.ListSolutionsResult, nil
}

func (m *MockSolutionService) GetSolution(_ context.Context, solutionUID string) (*megaport.Solution, error) {
	m.GetSolutionCallCount++
	if m.GetSolutionCallCount <= len(m.GetSolutionErrs) {
		if err := m.GetSolutionErrs[m.GetSolutionCallCount-1]; err != nil {
			return nil, err
		}
	}
	if m.GetSolutionErr != nil {
		return nil, m.GetSolutionErr
	}
	if m.ForceNilGetSolution {
		return nil, nil
	}
	if len(m.GetSolutionResults) > 0 {
		idx := min(m.GetSolutionCallCount, len(m.GetSolutionResults)) - 1
		return m.GetSolutionResults[idx], nil
	}
	if m.GetSolutionResult != nil {
		return m.GetSolutionResult, nil
	}
	return &megaport.Solution{
		UID:                solutionUID,
		Type:               megaport.SolutionTypeDCI,
		Name:               "Mock DCI",
		Active:             true,
		ProvisioningStatus: megaport.SERVICE_LIVE,
	}, nil
}

func (m *MockSolutionService) GetSolutionBillable(_ context.Context, solutionUID string) (*megaport.SolutionBillable, error) {
	m.BillableCallCounter++
	m.CapturedBillableUID = solutionUID
	if m.GetSolutionBillableErr != nil {
		return nil, m.GetSolutionBillableErr
	}
	return m.GetSolutionBillableResult, nil
}

func (m *MockSolutionService) UpdateSolution(_ context.Context, req *megaport.UpdateSolutionRequest) error {
	m.CapturedUpdateRequest = req
	m.MutationCallCount++
	return m.UpdateSolutionErr
}

func (m *MockSolutionService) GetSolutionCancellationCharges(_ context.Context, solutionUID string) (*megaport.SolutionCancellationCharges, error) {
	m.CancellationChargesCallCount++
	if m.CancellationChargesErr != nil {
		return nil, m.CancellationChargesErr
	}
	return m.CancellationChargesResult, nil
}

func (m *MockSolutionService) CancelSolution(_ context.Context, req *megaport.CancelSolutionRequest) error {
	m.CapturedCancelRequest = req
	m.MutationCallCount++
	return m.CancelSolutionErr
}

func (m *MockSolutionService) LockSolution(_ context.Context, solutionUID string) error {
	m.CapturedLockUID = solutionUID
	m.MutationCallCount++
	return m.LockSolutionErr
}

func (m *MockSolutionService) UnlockSolution(_ context.Context, solutionUID string) error {
	m.CapturedUnlockUID = solutionUID
	m.MutationCallCount++
	return m.UnlockSolutionErr
}
