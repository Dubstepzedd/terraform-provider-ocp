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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func runProjectUpdate(t *testing.T, dryRunPayload map[string]interface{}) (*resource.UpdateResponse, []bool) {
	t.Helper()

	var dryruns []bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		var data map[string]interface{}
		switch gqlReq.Operation {
		case "updateProject":
			input := gqlReq.Variables["input"].(map[string]interface{})
			dryrun := input["dryrun"].(bool)
			dryruns = append(dryruns, dryrun)
			if dryrun {
				data = dryRunPayload
			} else {
				data = map[string]interface{}{"__typename": "VirtualHostNode", "id": "vm-1"}
			}
		default:
			data = map[string]interface{}{
				"id":                   "vm-1",
				"customer":             map[string]interface{}{"id": "cust-1"},
				"dataProtectionPolicy": map[string]interface{}{"id": "dpp-1"},
				"domain":               map[string]interface{}{"id": "dom-1"},
				"project":              map[string]interface{}{"id": "proj-new"},
				"template":             map[string]interface{}{"id": "temp-1"},
				"tier":                 map[string]interface{}{"id": "tier-1"},
				"tagList":              map[string]interface{}{"edges": []interface{}{}},
				"ipAddressList":        map[string]interface{}{"edges": []interface{}{}},
				"localDiskList":        map[string]interface{}{"edges": []interface{}{}},
				"networkInterfaceList": []interface{}{},
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": data}})
	}))
	t.Cleanup(server.Close)

	r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	stateModel := vmResourceModel{
		ID:                     types.StringValue("vm-1"),
		CustomerID:             types.StringValue("cust-1"),
		DataProtectionPolicyID: types.StringValue("dpp-1"),
		DomainID:               types.StringValue("dom-1"),
		ProjectID:              types.StringValue("proj-old"),
		TemplateID:             types.StringValue("temp-1"),
		TierID:                 types.StringValue("tier-1"),
		NICS:                   types.ListNull(nicObjectType),
		Disks:                  types.ListNull(diskObjectType),
		Tags:                   types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(time.Minute),
			Read:   timetypes.NewGoDurationValue(time.Minute),
			Update: timetypes.NewGoDurationValue(time.Minute),
			Delete: timetypes.NewGoDurationValue(time.Minute),
		},
	}
	planModel := stateModel
	planModel.ProjectID = types.StringValue("proj-new")

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planModel).HasError())
	state := tfsdk.State{Schema: schemaResp.Schema}
	require.False(t, state.Set(ctx, &stateModel).HasError())

	resp := &resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
	return resp, dryruns
}

func TestVMUpdate_ProjectIncompatibleStopsAfterDryRun(t *testing.T) {
	resp, dryruns := runProjectUpdate(t, map[string]interface{}{
		"__typename":                     "VirtualHostUpdatedProjectDryrun",
		"ok":                             false,
		"incompatibleNetworkList":        []interface{}{map[string]interface{}{"id": "net-1", "name": "example-net"}},
		"incompatiblePatchingWindowList": []interface{}{map[string]interface{}{"id": "pw-1", "name": "example-window"}},
		"incompatibleDomainList":         []interface{}{map[string]interface{}{"id": "dom-1", "name": "example-domain"}},
		"incompatibleDedicatedClusterList": []interface{}{
			map[string]interface{}{"id": "cl-1", "name": "example-cluster"},
		},
	})

	require.True(t, resp.Diagnostics.HasError())
	detail := resp.Diagnostics.Errors()[0].Detail()
	for _, want := range []string{"example-net (net-1)", "example-window (pw-1)", "example-domain (dom-1)", "example-cluster (cl-1)"} {
		require.Contains(t, detail, want)
	}
	require.Equal(t, []bool{true}, dryruns)
}

func TestVMUpdate_ProjectCompatibleAppliesAfterDryRun(t *testing.T) {
	resp, dryruns := runProjectUpdate(t, map[string]interface{}{
		"__typename":                       "VirtualHostUpdatedProjectDryrun",
		"ok":                               true,
		"incompatibleNetworkList":          []interface{}{},
		"incompatiblePatchingWindowList":   []interface{}{},
		"incompatibleDomainList":           []interface{}{},
		"incompatibleDedicatedClusterList": []interface{}{},
	})

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, []bool{true, false}, dryruns)

	var got vmResourceModel
	require.False(t, resp.State.Get(context.Background(), &got).HasError())
	require.Equal(t, "proj-new", got.ProjectID.ValueString())
}

func TestVMSchema_ProjectIDDoesNotRequireReplace(t *testing.T) {
	var schemaResp resource.SchemaResponse
	(&vmResource{}).Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	attribute, ok := schemaResp.Schema.Attributes["project_id"].(interface{ StringPlanModifiers() []planmodifier.String })
	require.True(t, ok)

	for _, modifier := range attribute.StringPlanModifiers() {
		resp := &planmodifier.StringResponse{}
		modifier.PlanModifyString(context.Background(), planmodifier.StringRequest{
			State:       tfsdk.State{Raw: tftypes.NewValue(tftypes.String, "proj-old")},
			Plan:        tfsdk.Plan{Raw: tftypes.NewValue(tftypes.String, "proj-new")},
			StateValue:  types.StringValue("proj-old"),
			PlanValue:   types.StringValue("proj-new"),
			ConfigValue: types.StringValue("proj-new"),
		}, resp)
		require.Empty(t, resp.RequiresReplace)
	}
}
