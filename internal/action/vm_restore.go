// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package action

import (
	"context"
	"errors"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ action.ActionWithConfigure = &vmRestoreAction{}

func NewVMRestoreAction() action.Action { return &vmRestoreAction{} }

type vmRestoreAction struct{ client *client.OCPClient }

type vmRestoreActionModel struct {
	VMID             types.String `tfsdk:"vm_id"`
	SnapshotID       types.String `tfsdk:"snapshot_id"`
	NetworkIsolation types.String `tfsdk:"network_isolation"`
}

func (a *vmRestoreAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_restore"
}
func (a *vmRestoreAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	a.client = req.ProviderData.(*client.OCPClient)
}
func (a *vmRestoreAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Action restoring a virtual machine from a snapshot group and awaiting its task." +
			" The task ends waiting for approval, which is reported as a warning; approve or cancel it with `ocp_vm_restore_decision`.",
		Attributes: map[string]schema.Attribute{
			"vm_id": schema.StringAttribute{Required: true, Description: "ID of the virtual machine (`ocp_vm`) to restore."},
			"snapshot_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the snapshot group (`ocp_vm_snapshot`) to restore from.",
			},
			"network_isolation": schema.StringAttribute{
				Optional:    true,
				Description: "Allowed values: `NONE`, `FULL` & `MGMT_ONLY`. When omitted, the API default is used.",
				Validators:  []validator.String{stringvalidator.OneOf("NONE", "FULL", "MGMT_ONLY")},
			},
		},
	}
}

const vmRestoreMutation = `
mutation restore($input: VirtualHostRestoreInput!) {
  data: virtualHostRestore(input: $input) {
    __typename
    ... on TaskExecutionNode { id }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
`

func (a *vmRestoreAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var data vmRestoreActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	datastoreSnapshotID, err := a.client.GetDatastoreSnapshotID(
		ctx, data.SnapshotID.ValueString(), data.VMID.ValueString(), &client.DoOpts{Diags: &resp.Diagnostics},
	)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	input := map[string]interface{}{
		"virtualHost":       data.VMID.ValueString(),
		"datastoreSnapshot": datastoreSnapshotID,
	}
	if utils.IsKnown(data.NetworkIsolation) {
		input["networkIsolation"] = data.NetworkIsolation.ValueString()
	}

	var res client.NodeGQL
	if err := a.client.DoMutate(
		ctx,
		client.GQLRequest{Query: vmRestoreMutation, Variables: map[string]interface{}{"input": input}, Operation: "restore"},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	if err := a.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		var awaiting *client.TaskAwaitingActionError
		if errors.As(err, &awaiting) {
			resp.Diagnostics.AddWarning(
				"Restore is waiting for approval",
				"The virtual machine has been restored, but OCP keeps the task open until the restore is approved or cancelled. "+
					"Use the ocp_vm_restore_decision action with APPROVE or CANCELED. OCP approves it by itself after 24 hours.",
			)
			return
		}
		resp.Diagnostics.AddError("Client Error", err.Error())
	}
}
