// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func vmTagsPolicyModel(t *testing.T, policy string, tags ...string) vmResourceModel {
	t.Helper()
	tagSet, diags := types.SetValueFrom(context.Background(), types.StringType, tags)
	require.False(t, diags.HasError(), diags)
	return vmResourceModel{
		ID:                     types.StringValue("vm-1"),
		CustomerID:             types.StringValue("cust-1"),
		DataProtectionPolicyID: types.StringValue(policy),
		DomainID:               types.StringValue("dom-1"),
		ProjectID:              types.StringValue("proj-1"),
		TemplateID:             types.StringValue("temp-1"),
		TierID:                 types.StringValue("tier-1"),
		Hostname:               types.StringValue("example-vm"),
		Antivirus:              types.StringValue("NONE"),
		ClusterType:            types.StringValue("PRIMARY"),
		CoresPerSocket:         types.Int32Value(1),
		CpuCount:               types.Int32Value(1),
		MemorySizeGB:           types.Int32Value(4),
		NICS:                   types.ListNull(nicObjectType),
		Disks:                  types.ListNull(diskObjectType),
		Tags:                   tagSet,
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(time.Minute),
			Read:   timetypes.NewGoDurationValue(time.Minute),
			Update: timetypes.NewGoDurationValue(time.Minute),
			Delete: timetypes.NewGoDurationValue(time.Minute),
		},
	}
}

func TestVMUpdate_TagsAndPolicyInPlace(t *testing.T) {
	cases := []struct {
		name       string
		plan       vmResourceModel
		wantOps    []string
		wantInput  map[string]interface{}
		wantTaskID string
	}{
		{
			name:    "tags",
			plan:    vmTagsPolicyModel(t, "dpp-1", "tag-2", "tag-3"),
			wantOps: []string{"setTags", "get"},
			wantInput: map[string]interface{}{
				"virtualHost": "vm-1",
				"tagList":     []interface{}{"tag-2", "tag-3"},
			},
		},
		{
			name:    "policy",
			plan:    vmTagsPolicyModel(t, "dpp-2", "tag-1"),
			wantOps: []string{"setDataProtection", "", "get"},
			wantInput: map[string]interface{}{
				"virtualHost":          "vm-1",
				"dataProtectionPolicy": "dpp-2",
			},
			wantTaskID: "task-1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var ops []string
			var mutationInput map[string]interface{}
			var polledTask interface{}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var gqlReq client.GQLRequest
				if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				mu.Lock()
				ops = append(ops, gqlReq.Operation)
				mu.Unlock()

				var data map[string]interface{}
				switch gqlReq.Operation {
				case "setTags":
					mu.Lock()
					mutationInput = gqlReq.Variables["input"].(map[string]interface{})
					mu.Unlock()
					data = map[string]interface{}{"data": map[string]interface{}{"__typename": "VirtualHostTagSet"}}
				case "setDataProtection":
					mu.Lock()
					mutationInput = gqlReq.Variables["input"].(map[string]interface{})
					mu.Unlock()
					data = map[string]interface{}{"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"}}
				case "get":
					nodes := []interface{}{}
					for _, id := range []string{"tag-2", "tag-3"} {
						nodes = append(nodes, map[string]interface{}{"node": map[string]interface{}{"id": id}})
					}
					data = map[string]interface{}{"data": map[string]interface{}{
						"id":                   "vm-1",
						"customer":             map[string]interface{}{"id": "cust-1"},
						"dataProtectionPolicy": map[string]interface{}{"id": "dpp-1"},
						"domain":               map[string]interface{}{"id": "dom-1"},
						"project":              map[string]interface{}{"id": "proj-1"},
						"template":             map[string]interface{}{"id": "temp-1"},
						"tier":                 map[string]interface{}{"id": "tier-1"},
						"tagList":              map[string]interface{}{"edges": nodes},
					}}
				default:
					mu.Lock()
					polledTask = gqlReq.Variables["id"]
					mu.Unlock()
					data = map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-1", "state": "SUCCESS"}}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
			}))
			defer server.Close()

			r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
			ctx := context.Background()
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			stateModel := vmTagsPolicyModel(t, "dpp-1", "tag-1")
			state := tfsdk.State{Schema: schemaResp.Schema}
			require.False(t, state.Set(ctx, &stateModel).HasError())
			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			require.False(t, plan.Set(ctx, &tc.plan).HasError())

			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Equal(t, tc.wantOps, ops)
			require.Equal(t, tc.wantInput, mutationInput)
			if tc.wantTaskID != "" {
				require.Equal(t, tc.wantTaskID, polledTask)
			}
		})
	}
}

func TestVMSchema_TagsAndPolicyDoNotRequireReplace(t *testing.T) {
	ctx := context.Background()
	r := &vmResource{}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	stateModel := vmTagsPolicyModel(t, "dpp-1", "tag-1")
	planModel := vmTagsPolicyModel(t, "dpp-2", "tag-2")
	state := tfsdk.State{Schema: schemaResp.Schema}
	require.False(t, state.Set(ctx, &stateModel).HasError())
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planModel).HasError())

	policy := schemaResp.Schema.Attributes["data_protection_policy_id"].(schema.StringAttribute)
	policyResp := &planmodifier.StringResponse{}
	for _, m := range policy.PlanModifiers {
		m.PlanModifyString(ctx, planmodifier.StringRequest{
			State: state, Plan: plan,
			StateValue: stateModel.DataProtectionPolicyID, PlanValue: planModel.DataProtectionPolicyID,
		}, policyResp)
	}
	require.False(t, policyResp.RequiresReplace)

	tags := schemaResp.Schema.Attributes["tag_ids"].(schema.SetAttribute)
	tagsResp := &planmodifier.SetResponse{}
	for _, m := range tags.PlanModifiers {
		m.PlanModifySet(ctx, planmodifier.SetRequest{
			State: state, Plan: plan,
			StateValue: stateModel.Tags, PlanValue: planModel.Tags,
		}, tagsResp)
	}
	require.False(t, tagsResp.RequiresReplace)
}
