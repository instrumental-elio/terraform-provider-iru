package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/dmcphearson/terraform-provider-iru/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// A wrong assignment map can remove apps and profiles from devices. These checks
// run before every write, and at plan where the values are known.

// overwriteError reports a map in Iru that a write would destroy.
type overwriteError struct{ message string }

func (e *overwriteError) Error() string { return e.message }

func existingMapError(blueprintID string) error {
	return &overwriteError{fmt.Sprintf("Blueprint %s already has an assignment map that differs from the "+
		"configuration. Overwriting it could remove apps and profiles from devices. Import it, then review "+
		"the plan:\n\n  terraform import iru_blueprint_assignment_map.<name> %s", blueprintID, blueprintID)}
}

func staleStateError(blueprintID string) error {
	return &overwriteError{fmt.Sprintf("The assignment map of blueprint %s changed in Iru after this plan "+
		"was made, so nothing was written. Run terraform plan again to review the change.", blueprintID)}
}

// needsWrite reads the map in Iru and reports whether planned must be written. It
// fails if the write would overwrite a map that Terraform has not seen. prior is the
// map in state, or nil when creating.
func (r *blueprintAssignmentMapResource) needsWrite(ctx context.Context, blueprintID string, prior *client.AssignmentMap, planned client.AssignmentMap) (bool, error) {
	blueprint, err := r.client.GetBlueprintMap(ctx, blueprintID)
	if err != nil {
		return false, fmt.Errorf("reading the assignment map of blueprint %s: %w", blueprintID, err)
	}
	current := blueprint.AssignmentMap
	switch {
	case current.Equal(planned):
		return false, nil
	case prior == nil && !current.IsEmpty():
		return false, existingMapError(blueprintID)
	case prior != nil && !current.Equal(*prior):
		return false, staleStateError(blueprintID)
	}
	return true, nil
}

// write brings the map in Iru to planned, with at most one write.
func (r *blueprintAssignmentMapResource) write(ctx context.Context, blueprintID string, prior *client.AssignmentMap, planned client.AssignmentMap) error {
	needed, err := r.needsWrite(ctx, blueprintID, prior, planned)
	if err != nil || !needed {
		return err
	}
	saved, err := r.client.UpdateBlueprintMap(ctx, blueprintID, planned)
	if err != nil {
		return fmt.Errorf("updating the assignment map of blueprint %s: %w", blueprintID, err)
	}
	if !saved.AssignmentMap.Equal(planned) {
		return fmt.Errorf("after the update, Iru returned a different assignment map for blueprint %s than the "+
			"one planned. Review the blueprint in Iru, then run terraform plan again", blueprintID)
	}
	return nil
}

// ModifyPlan warns when assignments are left behind, and checks a changed map.
func (r *blueprintAssignmentMapResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var prior, plan *blueprintAssignmentMapModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if prior != nil && (plan == nil || !plan.BlueprintID.Equal(prior.BlueprintID)) {
		resp.Diagnostics.AddWarning("Assignments stay in Iru",
			fmt.Sprintf("Terraform will forget the assignment map of blueprint %s, but its assignments stay in Iru. "+
				"Clearing them could remove apps and profiles from devices.", prior.BlueprintID.ValueString()))
		prior = nil // a replacement is checked as a create
	}
	if plan == nil || !req.Plan.Raw.IsFullyKnown() {
		return
	}
	resp.Diagnostics.Append(r.checkPlan(ctx, prior, *plan)...)
}

func (r *blueprintAssignmentMapResource) checkPlan(ctx context.Context, prior *blueprintAssignmentMapModel, plan blueprintAssignmentMapModel) diag.Diagnostics {
	planned, diags := plan.assignmentMap(ctx)
	if diags.HasError() {
		return diags
	}
	blueprintID := plan.BlueprintID.ValueString()
	var changed bool
	var err error
	if prior == nil {
		changed, err = r.needsWrite(ctx, blueprintID, nil, planned)
	} else {
		current, priorDiags := prior.assignmentMap(ctx)
		diags.Append(priorDiags...)
		changed = !current.Equal(planned)
	}
	if err == nil && changed && !diags.HasError() {
		if err = r.client.ValidateBlueprintMap(ctx, blueprintID, planned); err != nil {
			err = fmt.Errorf("validating the assignment map of blueprint %s: %w", blueprintID, err)
		}
	}
	diags.Append(planDiagnostics(err)...)
	return diags
}

// planDiagnostics makes a refusal an error. Any other failure is a warning, because
// a plan must also work with a read-only token.
func planDiagnostics(err error) diag.Diagnostics {
	var diags diag.Diagnostics
	switch {
	case err == nil:
	case isRefusal(err):
		diags.AddError("Assignment map refused", err.Error())
	default:
		diags.AddWarning("Could not check the assignment map",
			"The plan was not checked against Iru, and the apply may fail: "+err.Error())
	}
	return diags
}

func isRefusal(err error) bool {
	var overwrite *overwriteError
	if errors.As(err, &overwrite) || client.IsNotFound(err) {
		return true
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		return true
	}
	return false
}
