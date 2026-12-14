// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package action

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ action.ActionWithConfigure = &vmRestoreDecisionAction{}

func NewVMRestoreDecisionAction() action.Action { return &vmRestoreDecisionAction{} }

type vmRestoreDecisionAction struct{ client *client.OCPClient }

type vmRestoreDecisionActionModel struct {
	VMID      types.String `tfsdk:"vm_id"`
	Operation types.String `tfsdk:"operation"`
}

func (a *vmRestoreDecisionAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_restore_decision"
}
func (a *vmRestoreDecisionAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	a.client = req.ProviderData.(*client.OCPClient)
}
func (a *vmRestoreDecisionAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Action approving or cancelling a restore of a virtual machine that is waiting for a decision." +
			" It then waits, for up to 30 minutes, until the virtual machine is no longer `RESTORE_IN_PROGRESS` and fails if the restore task ended in failure.",
		Attributes: map[string]schema.Attribute{
			"vm_id": schema.StringAttribute{Required: true, Description: "ID of the virtual machine (`ocp_vm`) being restored."},
			"operation": schema.StringAttribute{
				Required: true,
				Description: "`APPROVE` finishes the restore. `CANCELED` cancels it and sets the task to canceled, which reverts" +
					" to the starting point.",
				Validators: []validator.String{stringvalidator.OneOf("APPROVE", "CANCELED")},
			},
		},
	}
}

const vmRestoreDecisionMutation = `
mutation decide($input: VirtualHostReportRestoreStateInput!) {
  data: virtualHostReportRestoreState(input: $input) {
    __typename
    ... on SimpleResult { ok }
    ... on ValidationErrors { message errors { field messages } }
    ... on Error { message }
  }
}
`

const vmRestoreStatusQuery = `
query status($id: GlobalID!) {
  data: virtualHost(id: $id, required: false) {
    state
    taskExecutionList(filters: {task: {exact: VIRTUAL_HOST_RESTORE}}, first: 10) { edges { node { id state createdAt } } }
  }
}
`

var (
	restorePollInterval = 15 * time.Second
	restoreWaitTimeout  = 30 * time.Minute
	restorePollFailures = 3
)

func (a *vmRestoreDecisionAction) awaitRestore(ctx context.Context, vmID string, opts *client.DoOpts) error {
	ctx, cancel := context.WithTimeout(ctx, restoreWaitTimeout)
	defer cancel()

	ticker := time.NewTicker(restorePollInterval)
	defer ticker.Stop()

	failures := 0
	for {
		var res struct {
			Data *struct {
				State             string
				TaskExecutionList struct {
					Edges []struct {
						Node struct {
							ID        string
							State     string
							CreatedAt string
						}
					}
				}
			}
		}
		err := a.client.Do(ctx, client.GQLRequest{Query: vmRestoreStatusQuery, Variables: map[string]interface{}{"id": vmID}, Operation: "status"}, &res, opts)
		switch {
		case err != nil:
			failures++
			if failures >= restorePollFailures {
				return fmt.Errorf("reading the restore status: giving up after %d failures: %w", failures, err)
			}
		case res.Data == nil:
			return fmt.Errorf("virtual machine %s was not found while waiting for the restore", vmID)
		default:
			failures = 0
			if res.Data.State != "RESTORE_IN_PROGRESS" {
				tasks := res.Data.TaskExecutionList.Edges
				sort.Slice(tasks, func(i, j int) bool { return tasks[i].Node.CreatedAt > tasks[j].Node.CreatedAt })
				if len(tasks) > 0 && (tasks[0].Node.State == "FAILURE" || tasks[0].Node.State == "INVALID_INPUT") {
					return fmt.Errorf("restore task %s ended with state %s; the virtual machine is %s", tasks[0].Node.ID, tasks[0].Node.State, res.Data.State)
				}
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for the restore of %s timed out: %s", vmID, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (a *vmRestoreDecisionAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var data vmRestoreDecisionActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	input := map[string]interface{}{
		"virtualHost": data.VMID.ValueString(),
		"operation":   data.Operation.ValueString(),
	}
	var res struct {
		Typename string `json:"__typename"`
		OK       bool   `json:"ok"`
	}
	if err := a.client.DoMutate(
		ctx,
		client.GQLRequest{Query: vmRestoreDecisionMutation, Variables: map[string]interface{}{"input": input}, Operation: "decide"},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}
	if !res.OK {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("OCP did not accept %s (response %s)", data.Operation.ValueString(), res.Typename))
		return
	}

	if err := a.awaitRestore(ctx, data.VMID.ValueString(), &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Restore did not finish cleanly", err.Error())
	}
}
