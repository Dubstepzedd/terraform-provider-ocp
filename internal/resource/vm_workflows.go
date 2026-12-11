// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var workflowObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"workflow_id": types.StringType,
	"params_json": types.StringType,
	"can_fail":    types.BoolType,
}}

type workflowModel struct {
	WorkflowID types.String `tfsdk:"workflow_id"`
	ParamsJSON types.String `tfsdk:"params_json"`
	CanFail    types.Bool   `tfsdk:"can_fail"`
}

func workflowsAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Optional: true,
		Description: "Workflows to run on the VM when it is created. Only used at creation and never read back from OCP:" +
			" the value is kept as configured, importing a VM leaves it unset, and changing it later is recorded" +
			" with a plan warning but does not change or recreate the VM." +
			" OCP runs the workflows in list order and inserts any missing mandatory workflows at the start of the list," +
			" ordered by their default order.",
		PlanModifiers: []planmodifier.List{warnWhenWorkflowsChange{}},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"workflow_id": schema.StringAttribute{
					Required:    true,
					Description: "ID of the workflow, for example from the `ocp_workflow` data source.",
				},
				"params_json": schema.StringAttribute{
					Optional:    true,
					Description: "Parameters for the workflow as JSON, for example `jsonencode({ key = \"value\" })`. Not sent if unset.",
					Validators:  []validator.String{validJSON{}},
				},
				"can_fail": schema.BoolAttribute{
					Optional:    true,
					Description: "Whether the workflow is allowed to fail (OCP's `canFail`). Not sent if unset.",
				},
			},
		},
	}
}

func workflowsInput(ctx context.Context, workflows types.List, diags *diag.Diagnostics) []interface{} {
	var items []workflowModel
	diags.Append(workflows.ElementsAs(ctx, &items, false)...)

	input := make([]interface{}, 0, len(items))
	for _, item := range items {
		entry := map[string]interface{}{"workflow": item.WorkflowID.ValueString()}
		if utils.IsKnown(item.ParamsJSON) {
			entry["params"] = json.RawMessage(item.ParamsJSON.ValueString())
		}
		if utils.IsKnown(item.CanFail) {
			entry["canFail"] = item.CanFail.ValueBool()
		}
		input = append(input, entry)
	}
	return input
}

type validJSON struct{}

func (validJSON) Description(_ context.Context) string         { return "value must be valid JSON" }
func (validJSON) MarkdownDescription(_ context.Context) string { return "value must be valid JSON" }
func (validJSON) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !json.Valid([]byte(req.ConfigValue.ValueString())) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid JSON", "The value must be valid JSON, for example jsonencode({ key = \"value\" }).")
	}
}

type warnWhenWorkflowsChange struct{}

func (warnWhenWorkflowsChange) Description(_ context.Context) string {
	return "warns when the creation-only workflows change on an existing VM"
}
func (warnWhenWorkflowsChange) MarkdownDescription(ctx context.Context) string {
	return warnWhenWorkflowsChange{}.Description(ctx)
}
func (warnWhenWorkflowsChange) PlanModifyList(_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.PlanValue.IsUnknown() || req.PlanValue.Equal(req.StateValue) {
		return
	}
	resp.Diagnostics.AddAttributeWarning(
		req.Path,
		"Creation-only attribute changed",
		"workflows only apply when the VM is created. The new value is recorded, but it has no effect on the existing VM."+
			" To apply it, recreate the VM, for example with `terraform apply -replace=<address>`.",
	)
}
