package provider

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const adeDeviceType typedResource = "iru_ade_device"

var (
	fullDeviceConfig = attrs{"device_assignment": toBlueprint, "user_id": "u1", "asset_tag": "IT-0042",
		"tag_ids": []string{"t1", "t2"}, "ade_library_item_id": "l1"}
	fullDeviceState = deviceState(fullDeviceConfig)
	plainDevice     = attrs{"device_assignment": toBlueprint}
)

// deviceState returns the state of device e1, not enrolled, with the settings of config.
func deviceState(config attrs) attrs {
	return config.with(attrs{"id": "e1", "serial_number": "EXAMPLE001", "ade_integration_id": "a1"})
}

func serveADEDevices(devices ...client.ADEDevice) *adeDeviceServer {
	return &adeDeviceServer{devices: devices}
}

func TestADEDevice_ImportPlansNothing(t *testing.T) {
	routed := adeDevice("e1", "EXAMPLE001")
	routed.DeviceAssignment = &client.DeviceAssignment{Mode: "blueprint_routing"}
	for name, tc := range map[string]struct {
		device client.ADEDevice
		config attrs
	}{
		"every setting": {fullADEDevice(), fullDeviceConfig},
		"no setting":    {adeDevice("e1", "EXAMPLE001"), plainDevice},
		"routing":       {routed, attrs{"device_assignment": toRouting}},
	} {
		t.Run(name, func(t *testing.T) {
			api := serveADEDevices(tc.device)
			tf := adeDeviceType.terraform(t, api)
			expectNoDiagnostics(t, tf.validate(tc.config))
			imported, diags := tf.importByID("E1")
			expectNoDiagnostics(t, diags)
			expectValue(t, imported, tf.value(deviceState(tc.config)))
			tf.expectSettled(deviceState(tc.config), tc.config)
			api.expectRequests(t, getADEDevice("E1"), getADEDevice("e1"))
		})
	}
}

// Iru stores no asset tag as "" on some devices, which a configuration cannot say.
func TestADEDevice_EmptyAssetTag(t *testing.T) {
	device, empty := adeDevice("e1", "EXAMPLE001"), ""
	device.AssetTag = &empty
	api := serveADEDevices(device)
	tf := adeDeviceType.terraform(t, api)
	imported, diags := tf.importByID("e1")
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(deviceState(plainDevice)))
	tf.expectSettled(deviceState(plainDevice), plainDevice)
	api.expectRequests(t, getADEDevice("e1"), getADEDevice("e1"))
}

func TestADEDevice_Update(t *testing.T) {
	for name, tc := range map[string]struct {
		changes attrs
		body    string
	}{
		"routing": {attrs{"device_assignment": toRouting}, `{"device_assignment":{"mode":"blueprint_routing"}}`},
		"blueprint": {attrs{"device_assignment": attrs{"mode": "blueprint", "blueprint_id": "b2"}},
			`{"device_assignment":{"mode":"blueprint","blueprint_id":"b2"}}`},
		"user":      {attrs{"user_id": "u2"}, `{"user_id":"u2"}`},
		"asset tag": {attrs{"asset_tag": "IT-0043"}, `{"asset_tag":"IT-0043"}`},
		"one tag":   {attrs{"tag_ids": []string{"t2"}}, `{"tag_ids":["t2"]}`},
		"no tags":   {attrs{"tag_ids": nil}, `{"tag_ids":[]}`},
		"cleared": {attrs{"user_id": nil, "asset_tag": nil, "ade_library_item_id": nil},
			`{"user_id":null,"asset_tag":null,"ade_library_item_id":null}`},
	} {
		t.Run(name, func(t *testing.T) {
			api := serveADEDevices(fullADEDevice())
			tf := adeDeviceType.terraform(t, api)
			config := fullDeviceConfig.with(tc.changes)
			if tf.replaces(fullDeviceState, config) {
				t.Error("the change replaces the device")
			}
			updated, diags := tf.apply(fullDeviceState, config)
			expectNoDiagnostics(t, diags)
			expectValue(t, updated, tf.value(deviceState(config)))
			api.expectRequests(t, patchADEDevice("e1", tc.body))
			tf.expectSettled(deviceState(config), config)
		})
	}
}

func TestADEDevice_Drift(t *testing.T) {
	changed := fullADEDevice()
	changed.DeviceAssignment, changed.AssetTag, changed.TagIDs = nil, nil, []string{}
	api := serveADEDevices(changed)
	tf := adeDeviceType.terraform(t, api)
	// Iru has no assignment after the blueprint was deleted.
	drifted := fullDeviceState.with(attrs{"device_assignment": nil, "asset_tag": nil, "tag_ids": nil})
	expectValue(t, tf.read(fullDeviceState), tf.value(drifted))
	expectValue(t, tf.plan(drifted, fullDeviceConfig), tf.value(fullDeviceState))
	imported, diags := tf.importByID("e1")
	expectNoDiagnostics(t, diags)
	expectValue(t, imported, tf.value(drifted))
}

// An enrollment changes no setting in the state, so that it never blocks other plans.
func TestADEDevice_EnrolledLater(t *testing.T) {
	withoutBlueprint := fullDeviceState.with(attrs{"device_assignment": nil})
	for name, state := range map[string]attrs{
		"every setting": fullDeviceState, "no setting": deviceState(plainDevice), "no blueprint": withoutBlueprint,
	} {
		t.Run(name, func(t *testing.T) {
			tf := adeDeviceType.terraform(t, serveADEDevices(enrolled(fullADEDevice())))
			for range 2 { // the first read after the enrollment, and every later one
				read, diags := tf.terraform.read(tf.value(state))
				expectDiagnostic(t, diags, isWarning, "iru_device")
				expectDiagnostic(t, diags, isWarning, "d1")
				state = state.with(attrs{"device_id": "d1"})
				expectValue(t, read, tf.value(state))
			}
		})
	}
	tf := adeDeviceType.terraform(t, serveADEDevices(enrolled(fullADEDevice())))
	state := fullDeviceState.with(attrs{"device_id": "d1"})
	expectValue(t, tf.plan(state, fullDeviceConfig), tf.value(state))
}

// Iru forgets the device ID when the enrolled device is deleted, and takes changes again.
func TestADEDevice_NoLongerEnrolled(t *testing.T) {
	tf := adeDeviceType.terraform(t, serveADEDevices(adeDevice("e1", "EXAMPLE001")))
	expectValue(t, tf.read(fullDeviceState.with(attrs{"device_id": "d1"})), tf.value(deviceState(plainDevice)))
}

func TestADEDevice_EnrolledRefusals(t *testing.T) {
	api := serveADEDevices(enrolled(fullADEDevice()))
	tf := adeDeviceType.terraform(t, api)
	_, diags := tf.importByID("e1")
	expectDiagnostic(t, diags, isError, "iru_device")
	expectDiagnostic(t, diags, isError, "d1")
	api.expectRequests(t, getADEDevice("e1"))

	config := fullDeviceConfig.with(attrs{"asset_tag": "IT-0043"})
	known := fullDeviceState.with(attrs{"device_id": "d1"})
	kept, diags := tf.apply(known, config)
	expectDiagnostic(t, diags, isError, "iru_device")
	expectValue(t, kept, tf.value(known))
	api.expectRequests(t)

}

// Iru answers 409 when the device enrolled after the plan, but maybe for another reason.
func TestADEDevice_UpdateConflict(t *testing.T) {
	api := serveADEDevices(enrolled(fullADEDevice()))
	tf := adeDeviceType.terraform(t, api)
	kept, diags := tf.apply(fullDeviceState, fullDeviceConfig.with(attrs{"asset_tag": "IT-0043"}))
	for _, text := range []string{"Error updating ADE device", "Iru refused the change, as it does once a device has enrolled",
		"iru_device", "This device has enrolled."} {
		expectDiagnostic(t, diags, isError, text)
	}
	if strings.Contains(diags[0].Detail, "because it has enrolled") {
		t.Errorf("the enrollment is stated as certain: %s", diags[0].Detail)
	}
	expectValue(t, kept, tf.value(fullDeviceState))
	api.expectRequests(t, patchADEDevice("e1", `{"asset_tag":"IT-0043"}`))
}

func TestADEDevice_CreateRefused(t *testing.T) {
	api := serveADEDevices(fullADEDevice())
	tf := adeDeviceType.terraform(t, api)
	created, diags := tf.apply(nil, fullDeviceConfig)
	expectDiagnostic(t, diags, isError, "terraform import iru_ade_device.")
	expectValue(t, created, tf.value(nil))
	api.expectRequests(t)
}

func TestADEDevice_Destroy(t *testing.T) {
	api := serveADEDevices(fullADEDevice())
	tf := adeDeviceType.terraform(t, api)
	destroyed, diags := tf.destroy(fullDeviceState)
	expectDiagnostic(t, diags, isWarning, "unchanged in Iru")
	expectValue(t, destroyed, tf.value(nil))
	api.expectRequests(t)
}

func TestADEDevice_Gone(t *testing.T) {
	tf := adeDeviceType.terraform(t, serveADEDevices())
	expectValue(t, tf.read(fullDeviceState), tf.value(nil))
	kept, diags := tf.apply(fullDeviceState, plainDevice)
	expectDiagnostic(t, diags, isError, "not found")
	expectValue(t, kept, tf.value(fullDeviceState))
}

func TestADEDevice_ReadError(t *testing.T) {
	tf := adeDeviceType.terraform(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	_, diags := tf.terraform.read(tf.value(fullDeviceState))
	expectDiagnostic(t, diags, isError, "403")
}

func TestADEDevice_Validation(t *testing.T) {
	tf := adeDeviceType.terraform(t, serveADEDevices())
	for name, tc := range map[string]struct {
		changes attrs
		want    string // "" accepts
	}{
		"only the assignment":  {attrs{"user_id": nil, "asset_tag": nil, "tag_ids": nil, "ade_library_item_id": nil}, ""},
		"unknown":              {attrs{"user_id": unknown, "asset_tag": unknown, "tag_ids": unknown, "ade_library_item_id": unknown}, ""},
		"longest asset tag":    {attrs{"asset_tag": strings.Repeat("é", 128)}, ""},
		"asset tag with space": {attrs{"asset_tag": "IT 42"}, ""},
		"no assignment":        {assigned(nil), "device_assignment"},
		"no blueprint":         {assigned(attrs{"mode": "blueprint"}), "needs blueprint_id"},
		"empty user":           {attrs{"user_id": ""}, "at least 1"},
		"empty library item":   {attrs{"ade_library_item_id": ""}, "at least 1"},
		"empty asset tag":      {attrs{"asset_tag": ""}, "between 1 and 128"},
		"long asset tag":       {attrs{"asset_tag": strings.Repeat("a", 129)}, "between 1 and 128"},
		"padded asset tag":     {attrs{"asset_tag": "IT-0042 "}, "space"},
		"no tag in the set":    {attrs{"tag_ids": []string{}}, "at least 1"},
		"empty tag":            {attrs{"tag_ids": []string{""}}, "at least 1"},
	} {
		t.Run(name, func(t *testing.T) {
			diags := tf.validate(fullDeviceConfig.with(tc.changes))
			if tc.want == "" {
				expectNoDiagnostics(t, diags)
				return
			}
			expectDiagnostic(t, diags, isError, tc.want)
		})
	}
}

func TestADEDevice_List(t *testing.T) {
	api := serveADEDevices(fullADEDevice(), enrolled(adeDevice("e2", "EXAMPLE002")), adeDevice("e3", "EXAMPLE003"))
	names, diags := query(t, string(adeDeviceType), "serial_number", api, 100)
	expectNoDiagnostics(t, diags)
	if want := []string{"MacBook Air (EXAMPLE001)", "MacBook Air (EXAMPLE003)"}; !slices.Equal(names, want) {
		t.Errorf("listed %q, want %q", names, want)
	}
	api.expectRequests(t, itemRequest{"GET", adeDevicesPath, ""})

	c := newLocalClient(t, api)
	for serial, want := range map[string]string{"EXAMPLE001": "e1", "EXAMPLE002": "", "EXAMPLE": ""} {
		var ids []string
		for _, result := range runListWith(t, c, NewADEDeviceListResource, &serial) {
			var id types.String
			result.Resource.GetAttribute(t.Context(), path.Root("id"), &id)
			ids = append(ids, id.ValueString())
		}
		if strings.Join(ids, " ") != want {
			t.Errorf("filter %q: got %q, want %q", serial, ids, want)
		}
		if sent := api.queries[len(api.queries)-1]; sent.Get("apple__serial_number") != serial || sent.Get("is_enrolled") != "false" {
			t.Errorf("filter %q: sent %v", serial, sent)
		}
	}
}
