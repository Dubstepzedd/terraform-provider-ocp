// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func workflowList(t *testing.T, entries ...workflowModel) types.List {
	t.Helper()
	list, diags := types.ListValueFrom(context.Background(), workflowObjectType, entries)
	require.False(t, diags.HasError(), diags)
	return list
}

func vmWithWorkflows(t *testing.T, workflows types.List) vmResourceModel {
	t.Helper()
	return vmResourceModel{
		ID:                     types.StringValue("vm-1"),
		CustomerID:             types.StringValue("cust-1"),
		DataProtectionPolicyID: types.StringValue("dpp-1"),
		DomainID:               types.StringValue("dom-1"),
		ProjectID:              types.StringValue("proj-1"),
		TemplateID:             types.StringValue("temp-1"),
		TierID:                 types.StringValue("tier-1"),
		Hostname:               types.StringValue("test-vm"),
		Antivirus:              types.StringValue("NONE"),
		ClusterType:            types.StringValue("PRIMARY"),
		CoresPerSocket:         types.Int32Value(1),
		CpuCount:               types.Int32Value(1),
		MemorySizeGB:           types.Int32Value(4),
		NICS:                   emptyList(t, nicObjectType),
		Disks:                  emptyList(t, diskObjectType),
		Tags:                   types.SetNull(types.StringType),
		Workflows:              workflows,
		DecommissionWorkflows:  types.ListNull(workflowObjectType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(time.Minute),
			Read:   timetypes.NewGoDurationValue(time.Minute),
			Update: timetypes.NewGoDurationValue(time.Minute),
			Delete: timetypes.NewGoDurationValue(time.Minute),
		},
	}
}

func TestVMCreate_SendsWorkflows(t *testing.T) {
	tests := []struct {
		name      string
		workflows types.List
		want      interface{}
	}{
		{
			name: "params and canFail only when set",
			workflows: workflowList(t,
				workflowModel{WorkflowID: types.StringValue("wf-1"), ParamsJSON: types.StringValue(`{"a": 1}`), CanFail: types.BoolValue(false)},
				workflowModel{WorkflowID: types.StringValue("wf-2"), ParamsJSON: types.StringNull(), CanFail: types.BoolNull()},
			),
			want: []interface{}{
				map[string]interface{}{"workflow": "wf-1", "params": map[string]interface{}{"a": float64(1)}, "canFail": false},
				map[string]interface{}{"workflow": "wf-2"},
			},
		},
		{name: "nothing sent without workflows", workflows: types.ListNull(workflowObjectType), want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var input map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req client.GQLRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				switch {
				case req.Operation == "create":
					input = req.Variables["input"].(map[string]interface{})
					_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
						"__typename": "VirtualHostCreated", "virtualHost": map[string]interface{}{"id": "vm-1"}, "taskExecution": map[string]interface{}{"id": "task-1"},
					}}})
				case req.Variables["id"] != nil && req.Operation == "":
					_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-1", "state": "SUCCESS"}}})
				default:
					_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{"id": "vm-1"}}})
				}
			}))
			defer server.Close()

			ctx := context.Background()
			r := &vmResource{client: client.New(server.URL, "token", true, false)}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			model := vmWithWorkflows(t, tc.workflows)
			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			require.False(t, plan.Set(ctx, &model).HasError())
			resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

			r.Create(ctx, resource.CreateRequest{Plan: plan}, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.NotNil(t, input)
			if tc.want == nil {
				require.NotContains(t, input, "workflowListV2")
				return
			}
			require.Equal(t, tc.want, input["workflowListV2"])
		})
	}
}

func TestWorkflowsAttribute_WarnsOnlyWhenAnExistingVMChanges(t *testing.T) {
	existing := tftypes.NewValue(tftypes.String, "an existing VM")
	missing := tftypes.NewValue(tftypes.String, nil)
	old := workflowList(t, workflowModel{WorkflowID: types.StringValue("wf-1"), ParamsJSON: types.StringNull(), CanFail: types.BoolNull()})
	changed := workflowList(t, workflowModel{WorkflowID: types.StringValue("wf-2"), ParamsJSON: types.StringNull(), CanFail: types.BoolNull()})

	tests := []struct {
		name          string
		state, plan   tftypes.Value
		stateV, planV types.List
		wantWarnings  int
	}{
		{"a VM is created", missing, existing, types.ListNull(workflowObjectType), changed, 0},
		{"a VM is destroyed", existing, missing, old, types.ListNull(workflowObjectType), 0},
		{"the workflows are unchanged", existing, existing, old, old, 0},
		{"the workflows change", existing, existing, old, changed, 1},
		{"the workflows are removed", existing, existing, old, types.ListNull(workflowObjectType), 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := planmodifier.ListRequest{
				Path:       path.Root("workflows"),
				State:      tfsdk.State{Raw: tc.state},
				Plan:       tfsdk.Plan{Raw: tc.plan},
				StateValue: tc.stateV,
				PlanValue:  tc.planV,
			}
			resp := &planmodifier.ListResponse{PlanValue: tc.planV}

			warnWhenWorkflowsChange{}.PlanModifyList(context.Background(), req, resp)

			require.False(t, resp.Diagnostics.HasError())
			require.Len(t, resp.Diagnostics.Warnings(), tc.wantWarnings)
			require.Equal(t, tc.planV, resp.PlanValue, "the plan value must not be changed, so the VM is not replaced")
		})
	}
}

func TestVMUpdate_RecordsChangedWorkflowsEvenWhenNothingElseChanges(t *testing.T) {
	ctx := context.Background()
	r := &vmResource{}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	prior := vmWithWorkflows(t, workflowList(t, workflowModel{WorkflowID: types.StringValue("wf-1"), ParamsJSON: types.StringNull(), CanFail: types.BoolNull()}))
	changed := workflowList(t, workflowModel{WorkflowID: types.StringValue("wf-2"), ParamsJSON: types.StringValue(`{"a": 1}`), CanFail: types.BoolValue(true)})
	planned := vmWithWorkflows(t, changed)

	state := tfsdk.State{Schema: schemaResp.Schema}
	require.False(t, state.Set(ctx, &prior).HasError())
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planned).HasError())

	resp := &resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got types.List
	require.False(t, resp.State.GetAttribute(ctx, path.Root("workflows"), &got).HasError())
	require.True(t, changed.Equal(got), "Terraform reports an inconsistent result unless the planned value is stored")
}

func TestWorkflowsAttribute_RejectsParamsThatAreNotJSON(t *testing.T) {
	check := func(value types.String) bool {
		resp := &validator.StringResponse{}
		validJSON{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("params_json"), ConfigValue: value}, resp)
		return resp.Diagnostics.HasError()
	}

	require.False(t, check(types.StringValue(`{"key": "value", "n": [1, 2]}`)))
	require.False(t, check(types.StringNull()))
	require.False(t, check(types.StringUnknown()), "a value that is not known yet is checked when it is")
	require.True(t, check(types.StringValue(`{"key": `)))
	require.True(t, check(types.StringValue(`key = value`)))
}
