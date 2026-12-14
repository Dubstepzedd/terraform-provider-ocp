// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package action

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ action.ActionWithConfigure = &vmPowerAction{}

func NewVMPowerAction() action.Action { return &vmPowerAction{} }

type vmPowerAction struct{ client *client.OCPClient }

type vmPowerActionModel struct {
	VMID      types.String `tfsdk:"vm_id"`
	Operation types.String `tfsdk:"operation"`
}

func (a *vmPowerAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_power"
}
func (a *vmPowerAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	a.client = req.ProviderData.(*client.OCPClient)
}
func (a *vmPowerAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Action performing a power operation on a virtual machine and awaiting its task.",
		Attributes: map[string]schema.Attribute{
			"vm_id": schema.StringAttribute{Required: true, Description: "ID of the virtual machine (`ocp_vm`)."},
			"operation": schema.StringAttribute{
				Required: true,
				Description: "Allowed values: `POWER_ON`, `POWER_OFF`, `SHUTDOWN`, `RESET`, `SUSPEND`, `REBOOT`" +
					" & `EMERGENCY_RESET`.",
				Validators: []validator.String{stringvalidator.OneOf(
					"POWER_ON", "POWER_OFF", "SHUTDOWN", "RESET", "SUSPEND", "REBOOT", "EMERGENCY_RESET",
				)},
			},
		},
	}
}

const vmPowerMutation = `
mutation power($input: VirtualHostPowerOperationInput!) {
  data: virtualHostPowerOperation(input: $input) {
    __typename
    ... on TaskExecutionNode { id }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
`

func (a *vmPowerAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var data vmPowerActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var res client.NodeGQL
	if err := a.client.DoMutate(
		ctx,
		client.GQLRequest{
			Query: vmPowerMutation,
			Variables: map[string]interface{}{"input": map[string]interface{}{
				"virtualHost": data.VMID.ValueString(),
				"operation":   data.Operation.ValueString(),
			}},
			Operation: "power",
		},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	if err := a.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
	}
}
