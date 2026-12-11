package dci

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/megaport/megaport-cli/internal/base/output"
	"github.com/megaport/megaport-cli/internal/testutil"
	"github.com/megaport/megaport-cli/internal/utils"
	megaport "github.com/megaport/megaportgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// locationReader gives the result of a location read by ID.
type locationReader func(id int) (*megaport.LocationV3, error)

// fakeLocationService answers GetLocationByIDV3 with a locationReader. A call
// to another method of megaport.LocationService panics on the nil interface.
type fakeLocationService struct {
	megaport.LocationService
	read locationReader
}

func (f *fakeLocationService) GetLocationByIDV3(_ context.Context, id int) (*megaport.LocationV3, error) {
	return f.read(id)
}

// setupBuyMock logs in with the given mock and with the given location read
// for the length of a test. A nil read makes every location offer every Port speed in both diversity zones.
func setupBuyMock(t *testing.T, mock *MockSolutionService, read locationReader) {
	t.Helper()
	if read == nil {
		read = func(id int) (*megaport.LocationV3, error) {
			all := []int{1000, 10000, 100000, 400000}
			return testLocationZones(id, all, all), nil
		}
	}
	t.Cleanup(testutil.SetupLogin(func(c *megaport.Client) {
		c.SolutionService = mock
		c.LocationService = &fakeLocationService{read: read}
	}))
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
	defer func() {
		utils.ProvisionPollInterval = originalInterval
		utils.SetBuyConfirmPrompt(originalConfirm)
	}()

	tests := []struct {
		name          string
		flags         map[string]string
		confirm       bool
		setupMock     func(*MockSolutionService)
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
				m.BuyDCIErr = fmt.Errorf("speed not available")
			},
			expectedError: "speed not available",
			expectBuy:     true,
		},
		{
			name:    "empty response",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIResult = nil
			},
			expectedError: "empty response from API",
			expectBuy:     true,
		},
		{
			name:    "response without a UID",
			flags:   buyDCIFlags,
			confirm: true,
			setupMock: func(m *MockSolutionService) {
				m.BuyDCIResult = &megaport.BuyDCIResponse{}
			},
			expectedError: "no UID returned",
			expectBuy:     true,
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
			setupBuyMock(t, mock, nil)
			utils.SetBuyConfirmPrompt(func(string, []utils.BuyConfirmDetail, bool) bool { return tt.confirm })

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
				return nil, notFoundError()
			},
			expectedError: "failed to read A-End location 123",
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
			expectedError: "failed to read A-End location 123: location not found",
		},
		{
			name:  "no location returned",
			speed: "10000",
			locations: func(int) (*megaport.LocationV3, error) {
				return nil, nil
			},
			expectedError: "no A-End location found with ID: 123",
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

// An end with a diversity zone takes its Port speed from that zone only, as the API does.
func TestBuyDCI_PortSpeedInDiversityZone(t *testing.T) {
	tests := []struct {
		name      string
		aEndZone  string
		portSpeed int
	}{
		{"no zone uses the speeds of both zones", "", 1000},
		{"blue zone offers 1000 Ports", "blue", 1000},
		{"red zone offers only 10000 Ports", "red", 10000},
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
				"speed": "1000", "term": "12", "no-wait": "true", "yes": "true",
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
			assert.Equal(t, 1000, mock.CapturedBuyRequest.RateLimit, "DCI speed")
			assert.Equal(t, tt.portSpeed, mock.CapturedBuyRequest.PortSpeed, "Port speed")
			assert.Equal(t, tt.aEndZone, mock.CapturedBuyRequest.AEndDiversityZone)
		})
	}
}
