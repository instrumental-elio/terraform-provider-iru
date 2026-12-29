package client

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

const adeDeviceJSON = `{"id":"e1","ade_integration_id":"a1","device_id":null,` +
	`"device_assignment":{"mode":"blueprint","blueprint_id":"b1"},"user_id":"u1","asset_tag":null,"tag_ids":["t1"],` +
	`"ade_library_item_id":null,"apple":{"serial_number":"EXAMPLE001","model":"MacBook Air","device_family":"mac",` +
	`"os":"macos","color":"SILVER"},"enrollment_profile":{"status":"assigned","last_assignment_result":"success"}}`

func exampleADEDevice() ADEDevice {
	return ADEDevice{
		ID: "e1", ADEIntegrationID: "a1",
		DeviceAssignment:  &DeviceAssignment{Mode: "blueprint", BlueprintID: pointerTo("b1")},
		UserID:            pointerTo("u1"),
		TagIDs:            []string{"t1"},
		Apple:             ADEAppleDevice{SerialNumber: "EXAMPLE001", Model: "MacBook Air", DeviceFamily: pointerTo("mac")},
		EnrollmentProfile: ADEEnrollmentProfile{Status: "assigned", LastAssignmentResult: pointerTo("success")},
	}
}

func TestADEDevice_V2(t *testing.T) {
	ctx := context.Background()
	const one = `{"data":` + adeDeviceJSON + `}`
	null := json.RawMessage("null")
	c := answers{
		`GET /api/v2/ade-devices/e1`: one,
		`PATCH /api/v2/ade-devices/e1 {"device_assignment":{"mode":"blueprint_routing"}}`:                          one,
		`PATCH /api/v2/ade-devices/e1 {"user_id":null,"asset_tag":"IT-1","tag_ids":[],"ade_library_item_id":null}`: one,
	}.client(t)
	for operation, call := range map[string]func() (*ADEDevice, error){
		"read": func() (*ADEDevice, error) { return c.GetADEDevice(ctx, "e1") },
		"move": func() (*ADEDevice, error) {
			return c.UpdateADEDevice(ctx, "e1", ADEDeviceInput{DeviceAssignment: &DeviceAssignment{Mode: "blueprint_routing"}})
		},
		"clear": func() (*ADEDevice, error) {
			return c.UpdateADEDevice(ctx, "e1", ADEDeviceInput{
				UserID: null, AssetTag: json.RawMessage(`"IT-1"`), TagIDs: &[]string{}, ADELibraryItemID: null,
			})
		},
	} {
		if got, err := call(); err != nil || !reflect.DeepEqual(*got, exampleADEDevice()) {
			t.Errorf("%s: got %+v, %v", operation, got, err)
		}
	}
	if _, err := c.GetADEDevice(ctx, "gone"); !IsNotFound(err) {
		t.Errorf("reading a missing device gave %v", err)
	}
}

func TestADEDevice_V2List(t *testing.T) {
	notEnrolled := false
	const first, second = `{"data":[` + adeDeviceJSON + `]}`, `{"data":[{"id":"e2","device_assignment":null}]}`
	c := answers{
		`GET /api/v2/ade-devices?limit=500`:           first,
		`GET /api/v2/ade-devices?cursor=c2&limit=500`: second,
		`GET /api/v2/ade-devices?ade_integration_id=a1&apple__serial_number=EXAMPLE001&is_enrolled=false&limit=500`:           first,
		`GET /api/v2/ade-devices?ade_integration_id=a1&apple__serial_number=EXAMPLE001&cursor=c2&is_enrolled=false&limit=500`: second,
	}.client(t)
	for name, filter := range map[string]ADEDeviceFilter{
		"all":     {},
		"filters": {IntegrationID: "a1", SerialNumber: "EXAMPLE001", IsEnrolled: &notEnrolled},
	} {
		got, err := c.ListADEDevices(context.Background(), filter)
		if want := []ADEDevice{exampleADEDevice(), {ID: "e2"}}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: listed %+v, %v, want %+v", name, got, err, want)
		}
	}
}
