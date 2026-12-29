package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// The devices of Automated Device Enrollment (ADE) of API v2 (Preview).

const adeDevicesPath = "/api/v2/ade-devices"

// ADEDevice is a device that Apple Business Manager assigned to an integration.
type ADEDevice struct {
	ID               string `json:"id"`
	ADEIntegrationID string `json:"ade_integration_id"`
	// DeviceID is nil until the device enrolls.
	DeviceID *string `json:"device_id"`
	// DeviceAssignment is nil if the blueprint of the device was deleted.
	DeviceAssignment  *DeviceAssignment    `json:"device_assignment"`
	UserID            *string              `json:"user_id"`
	AssetTag          *string              `json:"asset_tag"`
	TagIDs            []string             `json:"tag_ids"`
	ADELibraryItemID  *string              `json:"ade_library_item_id"`
	Apple             ADEAppleDevice       `json:"apple"`
	EnrollmentProfile ADEEnrollmentProfile `json:"enrollment_profile"`
}

// ADEAppleDevice is the device as Apple reports it.
type ADEAppleDevice struct {
	SerialNumber string  `json:"serial_number"`
	Model        string  `json:"model"`
	DeviceFamily *string `json:"device_family"`
}

// ADEEnrollmentProfile is the enrollment profile of a device at Apple.
type ADEEnrollmentProfile struct {
	Status               string  `json:"status"`
	LastAssignmentResult *string `json:"last_assignment_result"`
}

// ADEDeviceInput holds the settings of a device. It omits nil fields. An explicit null
// clears a setting, and TagIDs replaces every tag.
type ADEDeviceInput struct {
	DeviceAssignment *DeviceAssignment `json:"device_assignment,omitempty"`
	UserID           json.RawMessage   `json:"user_id,omitempty"`
	AssetTag         json.RawMessage   `json:"asset_tag,omitempty"`
	TagIDs           *[]string         `json:"tag_ids,omitempty"`
	ADELibraryItemID json.RawMessage   `json:"ade_library_item_id,omitempty"`
}

// ADEDeviceFilter narrows a listing to the devices that match every field set.
type ADEDeviceFilter struct {
	IntegrationID string
	SerialNumber  string
	IsEnrolled    *bool
}

func (f ADEDeviceFilter) query() url.Values {
	query := url.Values{}
	if f.IntegrationID != "" {
		query.Set("ade_integration_id", f.IntegrationID)
	}
	if f.SerialNumber != "" {
		query.Set("apple__serial_number", f.SerialNumber)
	}
	if f.IsEnrolled != nil {
		query.Set("is_enrolled", strconv.FormatBool(*f.IsEnrolled))
	}
	return query
}

func adeDevicePath(id string) string { return adeDevicesPath + "/" + url.PathEscape(id) }

// ListADEDevices returns every device that matches filter, enrolled or not.
func (c *Client) ListADEDevices(ctx context.Context, filter ADEDeviceFilter) ([]ADEDevice, error) {
	return listV2[ADEDevice](ctx, c, adeDevicesPath, filter.query())
}

// GetADEDevice reads one device.
func (c *Client) GetADEDevice(ctx context.Context, id string) (*ADEDevice, error) {
	return getV2[ADEDevice](ctx, c, adeDevicePath(id))
}

// UpdateADEDevice changes the fields set in in and leaves the others as they are. Iru
// refuses it once the device has enrolled.
func (c *Client) UpdateADEDevice(ctx context.Context, id string, in ADEDeviceInput) (*ADEDevice, error) {
	return requestV2[ADEDevice](ctx, c.DoJSON, http.MethodPatch, adeDevicePath(id), in)
}
