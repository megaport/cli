package dci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"testing"
	"time"

	"github.com/megaport/megaport-cli/internal/base/exitcodes"
	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// locationReader gives the result of a location read by ID.
type locationReader func(id int) (*megaport.LocationV3, error)

// testLocationIDs are the location IDs that the buy tests order at.
var testLocationIDs = []int{1, 2, 11, 22, 123, 456}

// fakeLocationService answers ListLocationsV3 with the locations that a
// locationReader gives for testLocationIDs. A call to another method of
// megaport.LocationService panics on the nil interface.
type fakeLocationService struct {
	megaport.LocationService
	read      locationReader
	listCalls int
}

// ListLocationsV3 lists the location of each test ID. A read that returns
// megaport.ErrLocationNotFound leaves the location out of the list. Another
// error fails the list.
func (f *fakeLocationService) ListLocationsV3(context.Context) ([]*megaport.LocationV3, error) {
	f.listCalls++
	var locations []*megaport.LocationV3
	for _, id := range testLocationIDs {
		location, err := f.read(id)
		if errors.Is(err, megaport.ErrLocationNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		locations = append(locations, location)
	}
	return locations, nil
}

// setupBuyMock logs in with the given mock and with the given location read
// for the length of a test. A nil read makes every location offer every Port speed in both diversity zones.
// It returns the location service, so a test can count the reads of the list.
func setupBuyMock(t *testing.T, mock *MockSolutionService, read locationReader) *fakeLocationService {
	t.Helper()
	if read == nil {
		read = func(id int) (*megaport.LocationV3, error) {
			all := []int{1000, 10000, 100000, 400000}
			return testLocationZones(id, all, all), nil
		}
	}
	locations := &fakeLocationService{read: read}
	t.Cleanup(testutil.SetupLogin(func(c *megaport.Client) {
		c.SolutionService = mock
		c.LocationService = locations
	}))
	return locations
}

// testLocation returns a location that offers the given Port speeds in its red zone.
func testLocation(id int, speeds ...int) *megaport.LocationV3 {
	return &megaport.LocationV3{
		ID:   id,
		Name: fmt.Sprintf("Location %d", id),
		DiversityZones: &megaport.LocationV3DiversityZones{
			Red: &megaport.LocationV3DiversityZone{MegaportSpeedMbps: speeds},
		},
	}
}

// testLocationZones returns a location that offers the given Port speeds in
// its red and blue zones. A nil list gives a location without that zone.
func testLocationZones(id int, red, blue []int) *megaport.LocationV3 {
	zones := &megaport.LocationV3DiversityZones{}
	if red != nil {
		zones.Red = &megaport.LocationV3DiversityZone{MegaportSpeedMbps: red}
	}
	if blue != nil {
		zones.Blue = &megaport.LocationV3DiversityZone{MegaportSpeedMbps: blue}
	}
	return &megaport.LocationV3{ID: id, Name: fmt.Sprintf("Location %d", id), DiversityZones: zones}
}

var buyDCIFlags = map[string]string{
	"name":              "My DCI",
	"a-end-location-id": "123",
	"b-end-location-id": "456",
	"speed":             "10000",
	"term":              "12",
}

func TestBuyDCI(t *testing.T) {
	originalInterval := utils.ProvisionPollInterval
	utils.ProvisionPollInterval = time.Millisecond
	originalConfirm := utils.GetBuyConfirmPrompt()
	originalMaxRetries, originalNoRetry := utils.MaxRetries, utils.NoRetry
	defer func() {
		utils.ProvisionPollInterval = originalInterval
		utils.SetBuyConfirmPrompt(originalConfirm)
		utils.MaxRetries, utils.NoRetry = originalMaxRetries, originalNoRetry
	}()

	tests := []struct {
		name      string
		flags     map[string]string
		confirm   bool
		setupMock func(*MockSolutionService)
		// maxRetries and noRetry are the --max-retries and --no-retry of the test.
		maxRetries    int
		noRetry       bool
		expectedError string
		expectedOut   string
		expectBuy     bool
		check         func(*testing.T, *MockSolutionService)
	}{
		{
			name:        "flags, prints the new DCI UID",
			flags:       buyDCIFlags,
			confirm:     true,
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				req := m.CapturedBuyRequest
				assert.Equal(t, "My DCI", req.Name)
				assert.Equal(t, 123, req.AEndLocationID)
				assert.Equal(t, 456, req.BEndLocationID)
				assert.Equal(t, 10000, req.RateLimit)
				assert.Equal(t, 12, req.Term)
				assert.False(t, req.AutoRenewTerm)
				assert.False(t, req.WaitForProvision, "the SDK must not poll inside the order retry")
			},
		},
		{
			name: "optional flags reach the request",
			flags: map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": "10000", "term": "36", "auto-renew": "true",
				"service-level-reference": "PO-1", "a-end-diversity-zone": "blue", "b-end-diversity-zone": "red",
				"yes": "true",
			},
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				req := m.CapturedBuyRequest
				assert.Equal(t, 36, req.Term)
				assert.True(t, req.AutoRenewTerm)
				assert.Equal(t, "PO-1", req.ServiceLevelReference)
				assert.Equal(t, "blue", req.AEndDiversityZone)
				assert.Equal(t, "red", req.BEndDiversityZone)
			},
		},
		{
			name: "JSON input skips the confirmation",
			flags: map[string]string{
				"json": `{"name":"JSON DCI","aEndLocationId":1,"bEndLocationId":2,"speed":1000,"term":24,"autoRenewTerm":true}`,
			},
			confirm:     false,
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, "JSON DCI", m.CapturedBuyRequest.Name)
				assert.Equal(t, 24, m.CapturedBuyRequest.Term)
				assert.True(t, m.CapturedBuyRequest.AutoRenewTerm)
			},
		},
		{
			name:          "user declines the confirmation",
			flags:         buyDCIFlags,
			confirm:       false,
			expectedError: "cancelled by user",
		},
		{
			name: "invalid term is refused before the order",
			flags: map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": "10000", "term": "1",
			},
			confirm:       true,
			expectedError: "contract term",
		},
		{
			name:          "no input",
			flags:         map[string]string{},
			expectedError: "no input provided",
		},
		{
			name:    "API error",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = statusError(http.StatusBadRequest)
			},
			expectedError: "400",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 0, m.GetSolutionCallCount)
			},
		},
		{
			name:    "response that the SDK cannot read does not show as a failed order",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = &json.SyntaxError{}
			},
			expectedError: "is not known",
			expectBuy:     true,
		},
		{
			name:    "timeout of the order call does not show as a failed order",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = context.DeadlineExceeded
			},
			expectedError: "The order is possibly placed. Do not order it again before you check",
			expectBuy:     true,
		},
		{
			name:    "server error on the order call does not show as a failed order",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = statusError(http.StatusGatewayTimeout)
			},
			expectedError: "megaport-cli dci list",
			expectBuy:     true,
		},
		{
			name:    "no response and no error",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIResult = nil
			},
			expectedError: "was ordered but no UID returned. Do not order it again",
			expectBuy:     true,
		},
		{
			name:    "response without a UID",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIResult = &megaport.BuyDCIResponse{}
			},
			expectedError: "was ordered but no UID returned. Do not order it again",
			expectBuy:     true,
		},
		{
			name:    "SDK reports an accepted order without a UID",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = megaport.ErrDCIOrderResponseMissingSolution
			},
			expectedError: "was ordered but no UID returned. Do not order it again",
			expectBuy:     true,
		},
		{
			// With the retry for idempotent calls in place of the order-once
			// retry, the 503 is sent again and the user can get two DCIs.
			name:       "server error on the order call is not sent again",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 3,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIErr = statusError(http.StatusServiceUnavailable)
			},
			expectedError: "is not known",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 1, m.MutationCallCount, "one order call")
			},
		},
		{
			name:       "status read is tried again after a rate limit",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 2,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErrs = []error{rateLimitError(), rateLimitError()}
			},
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 3, m.GetSolutionCallCount)
			},
		},
		{
			name:       "status read stops after --max-retries",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 1,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = rateLimitError()
			},
			expectedError: "DCI new-dci-uid was ordered, but the wait for provisioning failed",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 2, m.GetSolutionCallCount)
			},
		},
		{
			name:       "--no-retry gives one status read",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 3,
			noRetry:    true,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = statusError(http.StatusServiceUnavailable)
			},
			expectedError: "DCI new-dci-uid was ordered, but the wait for provisioning failed",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 1, m.GetSolutionCallCount)
			},
		},
		{
			name:       "404 on a status read stops the wait",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 3,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = statusError(http.StatusNotFound)
			},
			expectedError: "DCI new-dci-uid was ordered, but the wait for provisioning failed",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 1, m.GetSolutionCallCount)
			},
		},
		{
			name:       "error that is not transient stops the wait on the first poll",
			flags:      buyDCIFlags,
			confirm:    true,
			maxRetries: 3,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionErr = statusError(http.StatusForbidden)
			},
			expectedError: "DCI new-dci-uid was ordered, but the wait for provisioning failed",
			expectBuy:     true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 1, m.GetSolutionCallCount)
			},
		},
		{
			name:    "waits until the DCI is provisioned",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResults = []*megaport.Solution{
					{UID: "new-dci-uid", Type: megaport.SolutionTypeDCI, ProvisioningStatus: "DEPLOYABLE"},
					{UID: "new-dci-uid", Type: megaport.SolutionTypeDCI, ProvisioningStatus: megaport.SERVICE_CONFIGURED},
				}
			},
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 2, m.GetSolutionCallCount)
			},
		},
		{
			name:    "DCI cancelled while provisioning",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.GetSolutionResult = &megaport.Solution{UID: "new-dci-uid", ProvisioningStatus: megaport.STATUS_CANCELLED}
			},
			expectedError: "terminal state",
			expectBuy:     true,
		},
		{
			name: "no-wait does not read the DCI",
			flags: map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": "10000", "term": "12", "no-wait": "true", "yes": "true",
			},
			expectedOut: "new-dci-uid",
			expectBuy:   true,
			check: func(t *testing.T, m *MockSolutionService) {
				assert.Equal(t, 0, m.GetSolutionCallCount)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
			if tt.setupMock != nil {
				tt.setupMock(mock)
			}
			locations := setupBuyMock(t, mock, nil)
			utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool { return tt.confirm })
			utils.MaxRetries, utils.NoRetry = tt.maxRetries, tt.noRetry

			cmd := newDCICommand(t, "buy")
			testutil.SetFlags(t, cmd, tt.flags)

			var err error
			out := output.CaptureOutput(func() {
				err = BuyDCI(cmd, nil, true)
			})

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
			} else {
				require.NoError(t, err)
				assert.Contains(t, out, tt.expectedOut)
			}
			assert.Equal(t, tt.expectBuy, mock.CapturedBuyRequest != nil, "buy call")
			if tt.expectBuy {
				assert.Equal(t, 1, locations.listCalls, "one read of the location list gives both locations")
			}
			if tt.check != nil {
				tt.check(t, mock)
			}
		})
	}
}

// TestBuyDCI_SpeedAtLocations checks that the command refuses an order before
// the confirmation and the buy call when a location does not offer the speed.
func TestBuyDCI_SpeedAtLocations(t *testing.T) {
	originalConfirm := utils.GetBuyConfirmPrompt()
	defer utils.SetBuyConfirmPrompt(originalConfirm)

	tests := []struct {
		name          string
		speed         string
		flags         map[string]string
		locations     locationReader
		expectedError string
		usageError    bool
		apiError      bool // the error must not have the usage exit code
	}{
		{
			name:  "requested zone does not offer the speed that the other zone offers",
			speed: "10000",
			flags: map[string]string{"a-end-diversity-zone": "red"},
			locations: func(id int) (*megaport.LocationV3, error) {
				return testLocationZones(id, []int{1000}, []int{10000, 1000}), nil
			},
			expectedError: "A-End location 123 (Location 123) does not offer a Port for a 10000 Mbps DCI in the red diversity zone, which needs a 10000 Mbps Port. The red diversity zone offers 1000 Mbps",
		},
		{
			name:  "location does not have the requested zone",
			speed: "10000",
			flags: map[string]string{"b-end-diversity-zone": "blue"},
			locations: func(id int) (*megaport.LocationV3, error) {
				return testLocationZones(id, []int{10000}, nil), nil
			},
			expectedError: "B-End location 456 (Location 456) does not have a blue diversity zone",
		},
		{
			name:  "location that does not exist",
			speed: "10000",
			locations: func(int) (*megaport.LocationV3, error) {
				return nil, megaport.ErrLocationNotFound
			},
			expectedError: "no A-End location found with ID: 123",
			usageError:    true,
		},
		{
			name:  "B-End location that does not exist",
			speed: "10000",
			locations: func(id int) (*megaport.LocationV3, error) {
				if id == 456 {
					return nil, megaport.ErrLocationNotFound
				}
				return testLocation(id, 10000), nil
			},
			expectedError: "no B-End location found with ID: 456",
			usageError:    true,
		},
		{
			name:  "404 from the location list is not a mistake in the input",
			speed: "10000",
			locations: func(int) (*megaport.LocationV3, error) {
				return nil, notFoundError()
			},
			expectedError: "failed to read the locations",
			apiError:      true,
		},
		{
			name:  "A-End does not offer the speed",
			speed: "10000",
			locations: func(id int) (*megaport.LocationV3, error) {
				if id == 123 {
					return testLocation(id, 100000, 1000), nil
				}
				return testLocation(id, 1000, 10000), nil
			},
			expectedError: "A-End location 123 (Location 123) does not offer a Port for a 10000 Mbps DCI, which needs a 10000 Mbps Port. The location offers 1000 or 100000 Mbps",
		},
		{
			name:  "B-End does not offer the speed",
			speed: "10000",
			locations: func(id int) (*megaport.LocationV3, error) {
				if id == 456 {
					return testLocation(id, 1000), nil
				}
				return testLocation(id, 1000, 10000), nil
			},
			expectedError: "B-End location 456 (Location 456) does not offer a Port for a 10000 Mbps DCI, which needs a 10000 Mbps Port. The location offers 1000 Mbps",
		},
		{
			name:  "location has no Ports",
			speed: "1000",
			locations: func(id int) (*megaport.LocationV3, error) {
				return &megaport.LocationV3{ID: id, Name: "No Ports"}, nil
			},
			expectedError: "A-End location 123 (No Ports) does not offer a Port for a 1000 Mbps DCI, which needs a 1000 or 10000 Mbps Port. The location offers no Ports",
		},
		{
			name:  "25000 Mbps needs 100000 Mbps Ports",
			speed: "25000",
			locations: func(id int) (*megaport.LocationV3, error) {
				return testLocation(id, 1000, 10000), nil
			},
			expectedError: "A-End location 123 (Location 123) does not offer a Port for a 25000 Mbps DCI, which needs a 100000 Mbps Port. The location offers 1000 or 10000 Mbps",
		},
		{
			name:  "each end can carry 1000 Mbps, but on a different Port speed",
			speed: "1000",
			locations: func(id int) (*megaport.LocationV3, error) {
				if id == 123 {
					return testLocation(id, 1000), nil
				}
				return testLocation(id, 10000), nil
			},
			expectedError: "locations 123 (Location 123) and 456 (Location 456) do not offer the same Port speed for a 1000 Mbps DCI, which needs a 1000 or 10000 Mbps Port at both ends. A-End: The location offers 1000 Mbps. B-End: The location offers 10000 Mbps",
		},
		{
			name:  "location read fails",
			speed: "10000",
			locations: func(int) (*megaport.LocationV3, error) {
				return nil, fmt.Errorf("location not found")
			},
			expectedError: "failed to read the locations: location not found",
			apiError:      true,
		},
		{
			name:  "nil location in the list",
			speed: "10000",
			locations: func(int) (*megaport.LocationV3, error) {
				return nil, nil
			},
			expectedError: "no A-End location found with ID: 123",
			usageError:    true,
		},
		{
			name:  "speed that a DCI is not sold at needs no location read",
			speed: "40000",
			locations: func(int) (*megaport.LocationV3, error) {
				t.Error("an invalid speed must not reach the API")
				return nil, nil
			},
			expectedError: "speed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
			setupBuyMock(t, mock, tt.locations)
			utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool {
				t.Error("the command must refuse the order before the confirmation")
				return false
			})

			cmd := newDCICommand(t, "buy")
			flags := map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": tt.speed, "term": "12",
			}
			maps.Copy(flags, tt.flags)
			testutil.SetFlags(t, cmd, flags)

			var err error
			output.CaptureOutput(func() {
				err = BuyDCI(cmd, nil, true)
			})

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.expectedError)
			if tt.usageError {
				var cliErr *exitcodes.CLIError
				require.ErrorAs(t, err, &cliErr)
				assert.Equal(t, exitcodes.Usage, cliErr.Code)
			}
			if tt.apiError {
				var cliErr *exitcodes.CLIError
				assert.False(t, errors.As(err, &cliErr), "a failed read of the locations has no usage exit code")
			}
			assert.Nil(t, mock.CapturedBuyRequest, "buy call")
		})
	}
}

func TestBuyDCI_Interactive(t *testing.T) {
	originalPrompt := utils.GetResourcePrompt()
	originalConfirm := utils.GetBuyConfirmPrompt()
	defer func() {
		utils.SetResourcePrompt(originalPrompt)
		utils.SetBuyConfirmPrompt(originalConfirm)
	}()
	utils.SetResourcePrompt(mockPromptSequence("Prompt DCI", "11", "22", "1000", "24", "y", "PO-9", "", ""))
	utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool { return true })

	mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
	setupBuyMock(t, mock, nil)

	cmd := newDCICommand(t, "buy")
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true", "no-wait": "true"})

	var err error
	out := output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.NoError(t, err)
	assert.Contains(t, out, "new-dci-uid")
	require.NotNil(t, mock.CapturedBuyRequest)
	assert.Equal(t, "Prompt DCI", mock.CapturedBuyRequest.Name)
	assert.Equal(t, 24, mock.CapturedBuyRequest.Term)
	assert.True(t, mock.CapturedBuyRequest.AutoRenewTerm)
}

func TestBuyDCI_InteractiveConflictsWithFlags(t *testing.T) {
	mock := &MockSolutionService{}
	setupBuyMock(t, mock, nil)

	cmd := newDCICommand(t, "buy")
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true", "name": "My DCI"})

	var err error
	output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.ErrorIs(t, err, utils.ErrInteractiveConflict)
	assert.Nil(t, mock.CapturedBuyRequest)
}

func TestBuyDCI_LoginError(t *testing.T) {
	defer testutil.SetupLoginError(fmt.Errorf("invalid token"))()

	cmd := newDCICommand(t, "buy")
	testutil.SetFlags(t, cmd, buyDCIFlags)

	var err error
	output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid token")
}

// TestBuyDCI_PortSpeed checks the Port speed that the command orders for each
// DCI speed: the smallest Port speed that can carry it and that both locations offer.
func TestBuyDCI_PortSpeed(t *testing.T) {
	all := []int{1000, 10000, 100000, 400000}
	tests := []struct {
		name      string
		speed     string
		aEnd      []int
		bEnd      []int
		rateLimit int
		portSpeed int
	}{
		{"1000 on 1000 Ports", "1000", all, all, 1000, 1000},
		{"1000 on 10000 Ports when one end has no 1000 Ports", "1000", all, []int{10000, 100000}, 1000, 10000},
		{"10000 on 10000 Ports", "10000", all, all, 10000, 10000},
		{"25000 on 100000 Ports", "25000", all, all, 25000, 100000},
		{"50000 on 100000 Ports", "50000", all, all, 50000, 100000},
		{"100000 on 100000 Ports", "100000", all, all, 100000, 100000},
		{"400000 on 400000 Ports", "400000", all, all, 400000, 400000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
			setupBuyMock(t, mock, func(id int) (*megaport.LocationV3, error) {
				if id == 123 {
					return testLocation(id, tt.aEnd...), nil
				}
				return testLocation(id, tt.bEnd...), nil
			})

			cmd := newDCICommand(t, "buy")
			testutil.SetFlags(t, cmd, map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": tt.speed, "term": "12", "no-wait": "true", "yes": "true",
			})

			var err error
			output.CaptureOutput(func() {
				err = BuyDCI(cmd, nil, true)
			})

			require.NoError(t, err)
			require.NotNil(t, mock.CapturedBuyRequest)
			assert.Equal(t, tt.rateLimit, mock.CapturedBuyRequest.RateLimit, "DCI speed")
			assert.Equal(t, tt.portSpeed, mock.CapturedBuyRequest.PortSpeed, "Port speed")
		})
	}
}

// An end with a diversity zone takes its Port speed from that zone only, as the
// API does. An end with no zone gets the zone that offers the Port speed, when
// only one zone of its location does.
func TestBuyDCI_PortSpeedInDiversityZone(t *testing.T) {
	tests := []struct {
		name      string
		speed     string
		aEndZone  string
		portSpeed int
		wantZone  string
	}{
		{"no zone, only blue offers 1000 Ports, so the order names blue", "1000", "", 1000, "blue"},
		{"no zone, both zones offer 10000 Ports, so Megaport selects", "10000", "", 10000, ""},
		{"blue zone offers 1000 Ports", "1000", "blue", 1000, "blue"},
		{"red zone offers only 10000 Ports", "1000", "red", 10000, "red"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
			setupBuyMock(t, mock, func(id int) (*megaport.LocationV3, error) {
				if id == 123 {
					return testLocationZones(id, []int{10000}, []int{1000, 10000}), nil
				}
				return testLocationZones(id, []int{1000, 10000}, []int{1000, 10000}), nil
			})

			cmd := newDCICommand(t, "buy")
			flags := map[string]string{
				"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
				"speed": tt.speed, "term": "12", "no-wait": "true", "yes": "true",
			}
			if tt.aEndZone != "" {
				flags["a-end-diversity-zone"] = tt.aEndZone
			}
			testutil.SetFlags(t, cmd, flags)

			var err error
			output.CaptureOutput(func() {
				err = BuyDCI(cmd, nil, true)
			})

			require.NoError(t, err)
			require.NotNil(t, mock.CapturedBuyRequest)
			assert.Equal(t, tt.portSpeed, mock.CapturedBuyRequest.PortSpeed, "Port speed")
			assert.Equal(t, tt.wantZone, mock.CapturedBuyRequest.AEndDiversityZone)
			assert.Empty(t, mock.CapturedBuyRequest.BEndDiversityZone, "both zones of the B-End offer the Port speed")
		})
	}
}

// statusError returns an API error with the given HTTP status.
func statusError(code int) error {
	return &megaport.ErrorResponse{Response: &http.Response{
		StatusCode: code,
		// ErrorResponse.Error reads the request.
		Request: &http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/test"}},
	}}
}

// rateLimitError returns a 429 that tells the client to try again with no
// delay, so a test of the retry does not sleep.
func rateLimitError() error {
	return &megaport.ErrorResponse{Response: &http.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": []string{"0"}},
		Request:    &http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/test"}},
	}}
}

// The B-End with no diversity zone gets the zone that offers the Port speed,
// when only one zone of its location does. The A-End is not changed.
func TestBuyDCI_PinsBEndDiversityZone(t *testing.T) {
	mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
	setupBuyMock(t, mock, func(id int) (*megaport.LocationV3, error) {
		if id == 456 {
			return testLocationZones(id, []int{1000}, []int{10000}), nil
		}
		return testLocationZones(id, []int{10000}, []int{10000}), nil
	})

	cmd := newDCICommand(t, "buy")
	testutil.SetFlags(t, cmd, map[string]string{
		"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
		"speed": "10000", "term": "12", "no-wait": "true", "yes": "true",
	})

	var err error
	out := output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.NoError(t, err)
	require.NotNil(t, mock.CapturedBuyRequest)
	assert.Equal(t, "blue", mock.CapturedBuyRequest.BEndDiversityZone)
	assert.Empty(t, mock.CapturedBuyRequest.AEndDiversityZone, "both zones of the A-End offer the Port speed")
	assert.Contains(t, out, "B-End diversity zone: blue (the only zone with a 10000 Mbps Port)")
}

// The confirmation names a diversity zone that the command selected.
func TestBuyDCI_ConfirmationShowsPinnedZone(t *testing.T) {
	originalConfirm := utils.GetBuyConfirmPrompt()
	defer utils.SetBuyConfirmPrompt(originalConfirm)

	zones := map[string]string{}
	utils.SetBuyConfirmPrompt(func(_ string, details []utils.BuyConfirmDetail, _ bool) bool {
		for _, d := range details {
			zones[d.Key] = d.Value
		}
		return true
	})

	mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
	setupBuyMock(t, mock, func(id int) (*megaport.LocationV3, error) {
		if id == 123 {
			return testLocationZones(id, []int{1000}, []int{10000}), nil
		}
		return testLocationZones(id, []int{10000}, []int{10000}), nil
	})

	cmd := newDCICommand(t, "buy")
	testutil.SetFlags(t, cmd, map[string]string{
		"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
		"speed": "10000", "term": "12", "no-wait": "true",
	})

	var err error
	output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.NoError(t, err)
	assert.Equal(t, "blue (the only zone with a 10000 Mbps Port)", zones["A-End Diversity Zone"])
	assert.Equal(t, "Selected by Megaport", zones["B-End Diversity Zone"])
}

// The wait for provisioning uses the deadline of the caller when the user set
// --timeout, and says that the DCI is ordered when the wait runs out of time.
func TestWaitForDCIProvision_Timeout(t *testing.T) {
	originalInterval := utils.ProvisionPollInterval
	utils.ProvisionPollInterval = time.Millisecond
	defer func() { utils.ProvisionPollInterval = originalInterval }()

	mock := &MockSolutionService{GetSolutionResult: &megaport.Solution{UID: "dci-1", ProvisioningStatus: "DEPLOYABLE"}}
	client := &megaport.Client{SolutionService: mock}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err := waitForDCIProvision(ctx, client, "My DCI", "dci-1", false)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	output.CaptureOutput(func() {
		err = dciWaitError("dci-1", err, true)
	})
	assert.Contains(t, err.Error(), "DCI dci-1 was ordered and is still provisioning. Do not order it again")
	assert.Contains(t, err.Error(), "megaport-cli dci status dci-1")
}

// Without a confirmation, the command prints the Port speed and the diversity
// zones that it selected, before it orders.
func TestBuyDCI_NoConfirmationPrintsSelection(t *testing.T) {
	originalConfirm := utils.GetBuyConfirmPrompt()
	defer utils.SetBuyConfirmPrompt(originalConfirm)
	utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool {
		t.Error("the command must not ask for a confirmation")
		return false
	})

	base := `"name":"My DCI","aEndLocationId":123,"bEndLocationId":456,"speed":1000,"term":12`
	tests := []struct {
		name  string
		flags map[string]string
	}{
		{"yes flag", map[string]string{
			"name": "My DCI", "a-end-location-id": "123", "b-end-location-id": "456",
			"speed": "1000", "term": "12", "no-wait": "true", "yes": "true",
		}},
		{"JSON input", map[string]string{"json": "{" + base + "}", "no-wait": "true"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockSolutionService{BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"}}
			// The A-End has 10000 Mbps Ports in its blue zone only, so a 1000 Mbps
			// DCI gets 10000 Mbps Ports and the A-End gets the blue zone.
			setupBuyMock(t, mock, func(id int) (*megaport.LocationV3, error) {
				if id == 123 {
					return testLocationZones(id, []int{100000}, []int{10000}), nil
				}
				return testLocationZones(id, []int{10000}, []int{10000}), nil
			})

			cmd := newDCICommand(t, "buy")
			testutil.SetFlags(t, cmd, tt.flags)

			var err error
			out := output.CaptureOutput(func() {
				err = BuyDCI(cmd, nil, true)
			})

			require.NoError(t, err)
			assert.Contains(t, out, `Ordering DCI "My DCI" at 1000 Mbps with 10000 Mbps Ports`)
			assert.Contains(t, out, "A-End diversity zone: blue (the only zone with a 10000 Mbps Port)")
			assert.Contains(t, out, "B-End diversity zone: Selected by Megaport")
		})
	}
}

// An order call that fails in a way that proves the API did not accept the
// order is a failed order. Each other failure can hide an accepted order.
func TestDCIOrderMayBePlaced(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"API refusal", statusError(http.StatusBadRequest), false},
		{"rate limit", statusError(http.StatusTooManyRequests), false},
		{"server error", statusError(http.StatusInternalServerError), true},
		{"gateway timeout", statusError(http.StatusGatewayTimeout), true},
		{"nil request", megaport.ErrBuyDCIRequestNil, false},
		{"connection refused", &url.Error{Op: "Post", Err: syscall.ECONNREFUSED}, false},
		{"failed name lookup", &url.Error{Op: "Post", Err: &net.DNSError{Err: "no such host"}}, false},
		{"connection reset", &url.Error{Op: "Post", Err: syscall.ECONNRESET}, true},
		{"deadline", context.DeadlineExceeded, true},
		{"response that the SDK cannot decode", &json.UnmarshalTypeError{}, true},
		{"unexpected end of the response", io.ErrUnexpectedEOF, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, dciOrderMayBePlaced(tt.err))
		})
	}
}

// The timeout of the command starts after the prompts, so the time that the
// user takes at the prompts does not count against it.
func TestBuyDCI_PromptTimeDoesNotCountAgainstTimeout(t *testing.T) {
	originalPrompt := utils.GetResourcePrompt()
	originalConfirm := utils.GetBuyConfirmPrompt()
	defer func() {
		utils.SetResourcePrompt(originalPrompt)
		utils.SetBuyConfirmPrompt(originalConfirm)
	}()

	const timeout = 200 * time.Millisecond
	answers := mockPromptSequence("Prompt DCI", "11", "22", "1000", "24", "y", "PO-9", "", "")
	first := true
	utils.SetResourcePrompt(func(resource, msg string, noColor bool) (string, error) {
		if first {
			first = false
			time.Sleep(timeout + 50*time.Millisecond)
		}
		return answers(resource, msg, noColor)
	})
	utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool {
		time.Sleep(timeout + 50*time.Millisecond)
		return true
	})

	mock := &deadlineSolutionService{MockSolutionService: MockSolutionService{
		BuyDCIResult: &megaport.BuyDCIResponse{SolutionUID: "new-dci-uid"},
	}}
	locations := &fakeLocationService{read: func(id int) (*megaport.LocationV3, error) {
		return testLocation(id, 1000), nil
	}}
	t.Cleanup(testutil.SetupLogin(func(c *megaport.Client) {
		c.SolutionService = mock
		c.LocationService = locations
	}))

	cmd := newDCICommand(t, "buy")
	// The root command registers --timeout as a persistent flag, so the test
	// gives the command a parent that does the same.
	root := &cobra.Command{Use: "megaport-cli"}
	root.PersistentFlags().Duration("timeout", 0, "")
	root.AddCommand(cmd)
	cmd.InheritedFlags()
	testutil.SetFlags(t, cmd, map[string]string{"interactive": "true", "no-wait": "true", "timeout": timeout.String()})

	var err error
	output.CaptureOutput(func() {
		err = BuyDCI(cmd, nil, true)
	})

	require.NoError(t, err)
	require.NoError(t, mock.ctxErr, "the context of the order call must not be at its end")
	assert.Greater(t, mock.remaining, timeout/2, "the order call gets a new timeout after the confirmation")
}

// deadlineSolutionService records the state of the context of the order call.
type deadlineSolutionService struct {
	MockSolutionService
	ctxErr    error
	remaining time.Duration
}

func (d *deadlineSolutionService) BuyDCI(ctx context.Context, req *megaport.BuyDCIRequest) (*megaport.BuyDCIResponse, error) {
	d.ctxErr = ctx.Err()
	if deadline, ok := ctx.Deadline(); ok {
		d.remaining = time.Until(deadline)
	}
	return d.MockSolutionService.BuyDCI(ctx, req)
}
