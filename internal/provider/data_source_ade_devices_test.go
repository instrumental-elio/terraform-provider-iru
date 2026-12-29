package provider

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// adeDevicesIn returns the results in state, the state of the data source.
func adeDevicesIn(t *testing.T, state tftypes.Value) (results []tftypes.Value, serialNumbers []string) {
	t.Helper()
	if err := attributesOf(t, state)["results"].As(&results); err != nil {
		t.Fatal(err)
	}
	for _, result := range results {
		var serialNumber string
		if err := attributesOf(t, result)["serial_number"].As(&serialNumber); err != nil {
			t.Fatal(err)
		}
		serialNumbers = append(serialNumbers, serialNumber)
	}
	return results, serialNumbers
}

// adeFilters has the query and the results that each set of filters must give.
var adeFilters = map[string]struct {
	filters map[string]any
	sent    url.Values
	want    []string
}{
	"none": {nil, url.Values{}, []string{"EXAMPLE001", "EXAMPLE002", "EXAMPLE003", "EXAMPLE004"}},
	"integration": {map[string]any{"ade_integration_id": "a2"},
		url.Values{"ade_integration_id": {"a2"}}, []string{"EXAMPLE004"}},
	"serial number": {map[string]any{"serial_number": "EXAMPLE002"},
		url.Values{"apple__serial_number": {"EXAMPLE002"}}, []string{"EXAMPLE002"}},
	"enrolled": {map[string]any{"is_enrolled": true}, url.Values{"is_enrolled": {"true"}}, []string{"EXAMPLE002"}},
	"not enrolled": {map[string]any{"is_enrolled": false, "ade_integration_id": "a1"},
		url.Values{"is_enrolled": {"false"}, "ade_integration_id": {"a1"}}, []string{"EXAMPLE001", "EXAMPLE003"}},
	"no match": {map[string]any{"serial_number": "EXAMPLE"}, url.Values{"apple__serial_number": {"EXAMPLE"}}, nil},
}

func TestADEDevices_Filters(t *testing.T) {
	other := adeDevice("e4", "EXAMPLE004")
	other.ADEIntegrationID = "a2"
	for name, tc := range adeFilters {
		t.Run(name, func(t *testing.T) {
			api := &adeDeviceServer{pageSize: 3, devices: []client.ADEDevice{
				fullADEDevice(), enrolled(adeDevice("e2", "EXAMPLE002")), adeDevice("e3", "EXAMPLE003"), other,
			}}
			srv := httptest.NewServer(api)
			t.Cleanup(srv.Close)
			state, ok := readDataSource(t, NewADEDevicesDataSource(), srv, tc.filters)
			if !ok {
				t.Fatal("read failed")
			}
			results, got := adeDevicesIn(t, state.Raw)
			if results == nil || !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			api.expectQueries(t, max((len(tc.want)+2)/3, 1), tc.sent)
		})
	}
}

// expectQueries wants a listing of this many pages, each with the filters want.
func (s *adeDeviceServer) expectQueries(t *testing.T, pages int, want url.Values) {
	t.Helper()
	if len(s.queries) != pages {
		t.Errorf("read %d pages, want %d", len(s.queries), pages)
	}
	for _, sent := range s.queries {
		sent.Del("limit")
		sent.Del("cursor")
		if sent.Encode() != want.Encode() {
			t.Errorf("sent %v, want %v", sent, want)
		}
	}
}

// An empty filter would otherwise list every device.
func TestADEDevices_EmptyFilter(t *testing.T) {
	tf := newTerraform(t, http.NotFoundHandler())
	schemas, err := tf.server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	object := schemas.DataSourceSchemas["iru_ade_devices"].ValueType().(tftypes.Object)
	for _, filter := range []string{"ade_integration_id", "serial_number"} {
		for value, valid := range map[string]bool{"": false, "x": true} {
			resp, err := tf.server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{
				TypeName: "iru_ade_devices", Config: dynamic(t, attrs{filter: value}.valueOf(object)),
			})
			if err != nil {
				t.Fatal(err)
			}
			if valid {
				expectNoDiagnostics(t, resp.Diagnostics)
				continue
			}
			expectDiagnostic(t, resp.Diagnostics, isError, filter)
		}
	}
}

func TestADEDevices_Results(t *testing.T) {
	emptyTag, unknownKind := fullADEDevice(), enrolled(fullADEDevice())
	emptyTag.AssetTag = new(string)
	unknownKind.DeviceAssignment, unknownKind.TagIDs = nil, []string{}
	unknownKind.Apple.DeviceFamily, unknownKind.EnrollmentProfile.LastAssignmentResult = nil, nil
	extra := attrs{"model": "MacBook Air", "device_family": "mac", "enrollment_profile_status": "assigned",
		"last_assignment_result": "success"}
	for name, tc := range map[string]struct {
		device client.ADEDevice
		want   attrs
	}{
		"not enrolled":    {fullADEDevice(), fullDeviceState.with(extra)},
		"empty asset tag": {emptyTag, fullDeviceState.with(extra).with(attrs{"asset_tag": nil})},
		"enrolled, with nulls": {unknownKind, fullDeviceState.with(extra).with(attrs{"device_id": "d1", "asset_tag": "changed",
			"device_assignment": nil, "tag_ids": nil, "device_family": nil, "last_assignment_result": nil})},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(serveADEDevices(tc.device))
			t.Cleanup(srv.Close)
			state, ok := readDataSource(t, NewADEDevicesDataSource(), srv, nil)
			if !ok {
				t.Fatal("read failed")
			}
			results, _ := adeDevicesIn(t, state.Raw)
			if len(results) != 1 {
				t.Fatalf("got %d results, want 1", len(results))
			}
			expectValue(t, results[0], tc.want.valueOf(results[0].Type().(tftypes.Object)))
		})
	}
}

func TestADEDevices_Error(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	if _, ok := readDataSource(t, NewADEDevicesDataSource(), srv, nil); ok {
		t.Error("the read succeeded; want an error")
	}
}
