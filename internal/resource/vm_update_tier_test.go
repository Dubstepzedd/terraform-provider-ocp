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
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestVMTierID_DoesNotRequireReplace(t *testing.T) {
	var schemaResp resource.SchemaResponse
	(&vmResource{}).Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	attribute, ok := schemaResp.Schema.Attributes["tier_id"].(rschema.StringAttribute)
	require.True(t, ok)

	raw := tftypes.NewValue(tftypes.String, "x")
	for _, modifier := range attribute.PlanModifiers {
		req := planmodifier.StringRequest{
			State:      tfsdk.State{Raw: raw},
			Plan:       tfsdk.Plan{Raw: raw},
			StateValue: types.StringValue("tier-1"),
			PlanValue:  types.StringValue("tier-2"),
		}
		resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
		modifier.PlanModifyString(context.Background(), req, resp)
		require.Empty(t, resp.RequiresReplace)
	}
}

func TestVMUpdate_ChangingTierSendsOnlyUpdateTier(t *testing.T) {
	var operations []string
	var tierInput map[string]interface{}
	var polledTask interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		var data interface{}
		switch {
		case gqlReq.Operation == "updateTier":
			operations = append(operations, gqlReq.Operation)
			tierInput = gqlReq.Variables["input"].(map[string]interface{})
			data = map[string]interface{}{"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"}}
		case gqlReq.Operation == "get":
			operations = append(operations, gqlReq.Operation)
			data = map[string]interface{}{"data": map[string]interface{}{
				"id":   "vm-1",
				"tier": map[string]interface{}{"id": "tier-2"},
			}}
		case gqlReq.Operation == "":
			operations = append(operations, "task")
			polledTask = gqlReq.Variables["id"]
			data = map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-1", "state": "SUCCESS"}}
		default:
			operations = append(operations, gqlReq.Operation)
			data = map[string]interface{}{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))
	defer server.Close()

	r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	stateModel := vmResourceModel{
		ID:                     types.StringValue("vm-1"),
		CustomerID:             types.StringValue("cust-1"),
		DataProtectionPolicyID: types.StringValue("dpp-1"),
		DomainID:               types.StringValue("dom-1"),
		ProjectID:              types.StringValue("proj-1"),
		TemplateID:             types.StringValue("temp-1"),
		TierID:                 types.StringValue("tier-1"),
		Hostname:               types.StringValue("example-host"),
		Note:                   types.StringValue("note"),
		Antivirus:              types.StringValue("NONE"),
		ClusterType:            types.StringValue("PRIMARY"),
		CoresPerSocket:         types.Int32Value(1),
		CpuCount:               types.Int32Value(1),
		MemorySizeGB:           types.Int32Value(4),
		NICS:                   types.ListNull(nicObjectType),
		Disks:                  types.ListNull(diskObjectType),
		Tags:                   types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(30 * time.Minute),
			Read:   timetypes.NewGoDurationValue(30 * time.Minute),
			Update: timetypes.NewGoDurationValue(30 * time.Minute),
			Delete: timetypes.NewGoDurationValue(30 * time.Minute),
		},
	}
	planModel := stateModel
	planModel.TierID = types.StringValue("tier-2")

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planModel).HasError())
	state := tfsdk.State{Schema: schemaResp.Schema}
	require.False(t, state.Set(ctx, &stateModel).HasError())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, map[string]interface{}{"virtualHost": "vm-1", "tier": "tier-2"}, tierInput)
	require.Equal(t, "task-1", polledTask)
	require.Equal(t, []string{"updateTier", "task", "get"}, operations)

	var got vmResourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "tier-2", got.TierID.ValueString())
}
