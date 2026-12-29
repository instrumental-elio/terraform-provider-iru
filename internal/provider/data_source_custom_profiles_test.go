package provider

import "testing"

func TestCustomProfilesDataSource(t *testing.T) {
	items := profileJSON("a", `["mac","tv"]`, ``) + `,` +
		itemJSON("custom_profile", `{"payload_identifier":null}`,
			`,"id":"i2","name":"Old","is_active":false,"install_on_device_families":[]`) + `,` +
		itemJSON("custom_profile", `null`, `,"id":"i3","name":"Opaque","install_on_device_families":["mac"]`)
	want := map[string]attrs{
		"Lock": {"id": "i1", "name": "Lock", "is_active": true, "payload_identifier": "com.example.wifi",
			"install_on_device_families": []string{"mac", "tv"}},
		"Old":    {"id": "i2", "name": "Old", "is_active": false, "install_on_device_families": []string{}},
		"Opaque": {"id": "i3", "name": "Opaque", "is_active": true, "install_on_device_families": []string{"mac"}},
	}
	for filter, names := range map[string][]string{"": {"Lock", "Old", "Opaque"}, "Old": {"Old"}, "Ol": {}} {
		t.Run("name "+filter, func(t *testing.T) {
			var query string
			filters := map[string]any{}
			if filter != "" {
				filters["name"] = filter
			}
			state, ok := readDataSource(t, NewCustomProfilesDataSource(), listItems(t, items, &query), filters)
			if !ok {
				t.Fatal("read failed")
			}
			expectResults(t, state.Raw, want, names)
			if query != "/api/v2/library-items?type=custom_profile" {
				t.Errorf("listed %s", query)
			}
		})
	}
}
