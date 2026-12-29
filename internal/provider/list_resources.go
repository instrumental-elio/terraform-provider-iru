package provider

import (
	"context"
	"fmt"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The list resource of each managed resource. list_results.go holds what they share.

func NewTagListResource() list.ListResource {
	return &iruListResource{
		typeName: "tag", filterAttr: "name", filterDesc: nameFilterDesc("tags"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			tags, err := c.ListTags(ctx)
			if err != nil {
				return nil, err
			}
			// Tags have no GET-by-id and the list item is the whole object.
			var out []listEntry
			for _, t := range tags {
				if filter != "" && t.Name != filter {
					continue
				}
				m := &tagModel{ID: types.StringValue(t.ID), Name: types.StringValue(t.Name)}
				out = append(out, listEntry{
					displayName: t.Name,
					identity:    idIdentityModel{ID: m.ID},
					load:        func(context.Context) (any, error) { return m, nil },
				})
			}
			return out, nil
		},
	}
}

func NewCustomScriptListResource() list.ListResource {
	return &iruListResource{
		typeName: "custom_script", filterAttr: "name", filterDesc: nameFilterDesc("custom scripts"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			items, err := c.ListCustomScripts(ctx)
			if err != nil {
				return nil, err
			}
			return byID(items, filter,
				func(s client.CustomScript) string { return s.Name },
				func(s client.CustomScript) string { return s.ID },
				func(ctx context.Context, id string) (any, error) {
					out, err := c.GetCustomScript(ctx, id)
					if err != nil {
						return nil, err
					}
					var m customScriptModel
					applyCustomScriptResponse(&m, out, customScriptModel{})
					return &m, nil
				}), nil
		},
	}
}

func NewCustomProfileListResource() list.ListResource {
	return &iruListResource{
		typeName: "custom_profile", filterAttr: "name", filterDesc: nameFilterDesc("custom profiles"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			items, err := c.ListCustomProfiles(ctx)
			if err != nil {
				return nil, err
			}
			return byID(items, filter,
				func(p client.CustomProfile) string { return p.Name },
				func(p client.CustomProfile) string { return p.ID },
				func(ctx context.Context, id string) (any, error) {
					out, err := c.GetCustomProfile(ctx, id)
					if err != nil {
						return nil, err
					}
					var m customProfileModel
					applyProfileResponse(&m, out)
					// Generated config needs profile_file; use the profile Iru holds.
					m.ProfileFile = types.StringValue(out.Profile)
					return &m, nil
				}), nil
		},
	}
}

func NewCustomAppListResource() list.ListResource {
	return &iruListResource{
		typeName: "custom_app", filterAttr: "name", filterDesc: nameFilterDesc("custom apps"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			items, err := c.ListCustomApps(ctx)
			if err != nil {
				return nil, err
			}
			return byID(items, filter,
				func(a client.CustomApp) string { return a.Name },
				func(a client.CustomApp) string { return a.ID },
				func(ctx context.Context, id string) (any, error) {
					out, err := c.GetCustomApp(ctx, id)
					if err != nil {
						return nil, err
					}
					var m customAppModel
					applyAppResponse(&m, out, customAppModel{})
					return &m, nil
				}), nil
		},
	}
}

func NewInHouseAppListResource() list.ListResource {
	return &iruListResource{
		typeName: "in_house_app", filterAttr: "name", filterDesc: nameFilterDesc("in-house apps"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			items, err := c.ListInHouseApps(ctx)
			if err != nil {
				return nil, err
			}
			return byID(items, filter,
				func(a client.InHouseApp) string { return a.Name },
				func(a client.InHouseApp) string { return a.ID },
				func(ctx context.Context, id string) (any, error) {
					out, err := c.GetInHouseApp(ctx, id)
					if err != nil {
						return nil, err
					}
					var m inHouseAppModel
					applyInHouseAppResponse(&m, out)
					return &m, nil
				}), nil
		},
	}
}

func NewBlueprintListResource() list.ListResource {
	return &iruListResource{
		typeName: "blueprint", filterAttr: "name", filterDesc: nameFilterDesc("blueprints"),
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			items, err := c.ListBlueprints(ctx)
			if err != nil {
				return nil, err
			}
			return byID(items, filter,
				func(b client.Blueprint) string { return b.Name },
				func(b client.Blueprint) string { return b.ID },
				func(ctx context.Context, id string) (any, error) {
					out, err := c.GetBlueprint(ctx, id)
					if err != nil {
						return nil, err
					}
					var m blueprintModel
					if diags := applyBlueprint(&m, out); diags.HasError() {
						return nil, fmt.Errorf("%v", diags)
					}
					return &m, nil
				}), nil
		},
	}
}

// NewBlueprintAssignmentListResource lists every library item assigned to each
// blueprint. Node IDs on map blueprints can't be read back, so results carry
// blueprint_id and library_item_id only.
func NewBlueprintAssignmentListResource() list.ListResource {
	return &iruListResource{
		typeName: "blueprint_assignment", filterAttr: "blueprint_id",
		filterDesc: "Only list assignments on the blueprint with this ID.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			blueprints, err := c.ListBlueprints(ctx)
			if err != nil {
				return nil, err
			}
			var out []listEntry
			for _, b := range blueprints {
				if filter != "" && b.ID != filter {
					continue
				}
				items, err := c.ListBlueprintLibraryItems(ctx, b.ID)
				if err != nil {
					return nil, err
				}
				for _, it := range items {
					m := &blueprintAssignmentModel{
						BlueprintID:      types.StringValue(b.ID),
						LibraryItemID:    types.StringValue(it.ID),
						AssignmentNodeID: types.StringNull(),
					}
					m.ID = types.StringValue(assignmentID(*m))
					out = append(out, listEntry{
						displayName: b.Name + " / " + it.Name,
						identity: blueprintAssignmentIdentityModel{
							BlueprintID: m.BlueprintID, LibraryItemID: m.LibraryItemID, AssignmentNodeID: m.AssignmentNodeID,
						},
						load: func(context.Context) (any, error) { return m, nil },
					})
				}
			}
			return out, nil
		},
	}
}

// NewDeviceListResource lists enrolled devices. The list endpoint returns the
// same fields as GET, so results are built without a request per device.
func NewDeviceListResource() list.ListResource {
	return &iruListResource{
		typeName: "device", filterAttr: "blueprint_id",
		filterDesc: "Only list devices on the blueprint with this ID.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			devices, err := c.ListDevices(ctx, client.DeviceFilter{BlueprintID: filter})
			if err != nil {
				return nil, err
			}
			out := make([]listEntry, 0, len(devices))
			for i := range devices {
				d := devices[i]
				name := d.Name
				if d.SerialNumber != "" {
					name += " (" + d.SerialNumber + ")"
				}
				out = append(out, listEntry{
					displayName: name,
					identity:    idIdentityModel{ID: types.StringValue(d.ID)},
					load: func(ctx context.Context) (any, error) {
						var m deviceModel
						if diags := applyDevice(ctx, &m, &d); diags.HasError() {
							return nil, fmt.Errorf("%v", diags)
						}
						return &m, nil
					},
				})
			}
			return out, nil
		},
	}
}

// NewDeviceNoteListResource lists device notes. Without device_id it reads the
// notes of every device, one request per device.
func NewDeviceNoteListResource() list.ListResource {
	return &iruListResource{
		typeName: "device_note", filterAttr: "device_id",
		filterDesc: "Only list notes on the device with this ID. Recommended on large tenants.",
		entries: func(ctx context.Context, c *client.Client, filter string) ([]listEntry, error) {
			devices := []client.Device{{ID: filter}}
			if filter == "" {
				var err error
				if devices, err = c.ListDevices(ctx, client.DeviceFilter{}); err != nil {
					return nil, err
				}
			}
			var out []listEntry
			for _, d := range devices {
				notes, err := c.ListDeviceNotes(ctx, d.ID)
				if err != nil {
					return nil, err
				}
				for i := range notes {
					m := &deviceNoteModel{DeviceID: types.StringValue(d.ID), Content: types.StringNull()}
					applyDeviceNote(m, &notes[i])
					name := noteText(notes[i].Content)
					if r := []rune(name); len(r) > 40 {
						name = string(r[:40]) + "..."
					}
					if d.Name != "" {
						name = d.Name + ": " + name
					}
					out = append(out, listEntry{
						displayName: name,
						identity:    deviceNoteIdentityModel{DeviceID: m.DeviceID, NoteID: m.NoteID},
						load:        func(context.Context) (any, error) { return m, nil },
					})
				}
			}
			return out, nil
		},
	}
}
