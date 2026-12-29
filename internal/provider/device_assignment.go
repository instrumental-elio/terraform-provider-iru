package provider

import (
	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The device_assignment of Automated Device Enrollment: how a device gets its blueprint.

const (
	assignBlueprint = "blueprint"
	assignByRouting = "blueprint_routing"
)

var deviceAssignmentTypes = map[string]attr.Type{"mode": types.StringType, "blueprint_id": types.StringType}

func deviceAssignmentAttribute(description string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Required:            true,
		MarkdownDescription: description,
		Validators:          []validator.Object{fieldOfMode{field: "blueprint_id", mode: assignBlueprint}},
		Attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "`blueprint` assigns the blueprint of `blueprint_id`, and `blueprint_routing` " +
					"lets Blueprint Routing choose one (see `iru_blueprint_routing`).",
				Validators: []validator.String{stringvalidator.OneOf(assignBlueprint, assignByRouting)},
			},
			"blueprint_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "ID of the blueprint. Required with the mode `blueprint`, and refused with the other.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
		},
	}
}

// deviceAssignmentToAPI returns the whole of assignment, which must be known.
func deviceAssignmentToAPI(assignment types.Object) *client.DeviceAssignment {
	return &client.DeviceAssignment{
		Mode:        stringField(assignment, "mode").ValueString(),
		BlueprintID: stringField(assignment, "blueprint_id").ValueStringPointer(),
	}
}

func deviceAssignmentFromAPI(assignment client.DeviceAssignment) types.Object {
	return types.ObjectValueMust(deviceAssignmentTypes, map[string]attr.Value{
		"mode":         types.StringValue(assignment.Mode),
		"blueprint_id": types.StringPointerValue(assignment.BlueprintID),
	})
}
