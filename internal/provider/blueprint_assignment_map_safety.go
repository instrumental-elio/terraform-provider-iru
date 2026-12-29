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

// existingMapError reports a map in Iru that a create would destroy.
type existingMapError struct {
	blueprintID string
	// replacing is set when the state still holds the map of another blueprint.
	replacing bool
}

func (e *existingMapError) Error() string {
	advice := "Import it, then review the plan:\n"
	if e.replacing {
		advice = "Take the old blueprint's map out of state, import this one, then review the plan:\n\n" +
			"  terraform state rm iru_blueprint_assignment_map.<name>"
	}
	return fmt.Sprintf("Blueprint %s already has an assignment map that differs from the configuration. "+
		"Overwriting it could remove apps and profiles from devices. %s\n"+
		"  terraform import iru_blueprint_assignment_map.<name> %s", e.blueprintID, advice, e.blueprintID)
}

func staleStateError(blueprintID string) error {
	return fmt.Errorf("the assignment map of blueprint %s changed in Iru after this plan was made, so nothing "+
		"was written. Run terraform plan again to review the change", blueprintID)
}

// writeError explains what a failed write may have left behind.
func writeError(blueprintID string, err error) error {
	outcome := "Iru may or may not have saved the change. Run terraform plan to see the current map before " +
		"applying again."
	var apiErr *client.APIError
	if client.IsNotFound(err) || errors.As(err, &apiErr) && apiErr.StatusCode < http.StatusInternalServerError {
		outcome = "Nothing was saved."
	}
	return fmt.Errorf("updating the assignment map of blueprint %s: %w\n\n%s", blueprintID, err, outcome)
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
		return false, &existingMapError{blueprintID: blueprintID}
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
		return writeError(blueprintID, err)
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
	forgets := prior != nil && (plan == nil || !plan.BlueprintID.Equal(prior.BlueprintID))
	if forgets {
		resp.Diagnostics.AddWarning("Assignments stay in Iru",
			fmt.Sprintf("Terraform will forget the assignment map of blueprint %s, but its assignments stay in Iru. "+
				"Clearing them could remove apps and profiles from devices.", prior.BlueprintID.ValueString()))
		prior = nil // a replacement is checked as a create
	}
	if plan == nil || !req.Plan.Raw.IsFullyKnown() {
		return
	}
	diags, err := r.checkPlan(ctx, prior, *plan)
	var existing *existingMapError
	if errors.As(err, &existing) {
		existing.replacing = forgets
	}
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(planDiagnostics(err)...)
}

// checkPlan checks a create against the map in Iru, and any change with a dry run.
func (r *blueprintAssignmentMapResource) checkPlan(ctx context.Context, prior *blueprintAssignmentMapModel, plan blueprintAssignmentMapModel) (diag.Diagnostics, error) {
	planned, diags := plan.assignmentMap(ctx)
	if diags.HasError() {
		return diags, nil
	}
	blueprintID := plan.BlueprintID.ValueString()
	if prior == nil {
		needed, err := r.needsWrite(ctx, blueprintID, nil, planned)
		if err != nil || !needed {
			return diags, err
		}
	} else {
		current, priorDiags := prior.assignmentMap(ctx)
		diags.Append(priorDiags...)
		if diags.HasError() || current.Equal(planned) {
			return diags, nil
		}
	}
	if err := r.client.ValidateBlueprintMap(ctx, blueprintID, planned); err != nil {
		return diags, fmt.Errorf("validating the assignment map of blueprint %s: %w", blueprintID, err)
	}
	return diags, nil
}

// planDiagnostics makes a failed check an error, unless the API could not be asked:
// a plan must also work with a read-only token.
func planDiagnostics(err error) diag.Diagnostics {
	var diags diag.Diagnostics
	switch {
	case err == nil:
	case isUnavailable(err):
		diags.AddWarning("Could not check the assignment map",
			"The plan was not checked against Iru, and the apply may fail: "+err.Error())
	default:
		diags.AddError("Assignment map check failed", err.Error())
	}
	return diags
}

// isUnavailable reports a failure to reach the API or to be authorised by it.
func isUnavailable(err error) bool {
	var transport *client.TransportError
	if errors.As(err, &transport) {
		return true
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return true
	}
	return apiErr.StatusCode >= http.StatusInternalServerError
}
