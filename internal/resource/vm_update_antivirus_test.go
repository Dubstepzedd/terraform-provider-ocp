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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func testVMModel(antivirus string) vmResourceModel {
	return vmResourceModel{
		ID:                     types.StringValue("vm-123"),
		CustomerID:             types.StringValue("cust-123"),
		DataProtectionPolicyID: types.StringValue("dpp-123"),
		DomainID:               types.StringValue("dom-123"),
		ProjectID:              types.StringValue("proj-123"),
		TemplateID:             types.StringValue("temp-123"),
		TierID:                 types.StringValue("tier-123"),
		Hostname:               types.StringValue("test-vm"),
		Antivirus:              types.StringValue(antivirus),
		ClusterType:            types.StringValue("STANDARD"),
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
}

func TestVMUpdate_ChangesAntivirusInPlace(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		wantType interface{}
		wantHas  bool
	}{
		{name: "enable", from: "NONE", to: "DEFENDER", wantHas: true, wantType: "DEFENDER"},
		{name: "switch type", from: "MCAFEE", to: "CORTEX", wantHas: true, wantType: "CORTEX"},
		{name: "disable", from: "DEFENDER", to: "NONE", wantHas: false, wantType: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedInput map[string]interface{}
			var polledTasks []interface{}

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var gqlReq client.GQLRequest
				if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}

				var data map[string]interface{}
				switch gqlReq.Operation {
				case "setAntivirus":
					capturedInput = gqlReq.Variables["input"].(map[string]interface{})
					data = map[string]interface{}{
						"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-av-1"},
					}
				case "get":
					data = map[string]interface{}{
						"data": map[string]interface{}{
							"id":                   "vm-123",
							"antivirusType":        tt.to,
							"customer":             map[string]interface{}{"id": "cust-123"},
							"dataProtectionPolicy": map[string]interface{}{"id": "dpp-123"},
							"domain":               map[string]interface{}{"id": "dom-123"},
							"project":              map[string]interface{}{"id": "proj-123"},
							"template":             map[string]interface{}{"id": "temp-123"},
							"tier":                 map[string]interface{}{"id": "tier-123"},
							"tagList":              map[string]interface{}{"edges": []interface{}{}},
							"localDiskList":        map[string]interface{}{"edges": []interface{}{}},
							"ipAddressList":        map[string]interface{}{"edges": []interface{}{}},
							"networkInterfaceList": []interface{}{},
						},
					}
				default:
					polledTasks = append(polledTasks, gqlReq.Variables["id"])
					data = map[string]interface{}{
						"taskExecution": map[string]interface{}{"id": "task-av-1", "state": "SUCCESS"},
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
			}))
			defer server.Close()

			r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
			ctx := context.Background()

			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			stateModel := testVMModel(tt.from)
			planModel := testVMModel(tt.to)

			plan := tfsdk.Plan{Schema: schemaResp.Schema}
			require.False(t, plan.Set(ctx, &planModel).HasError())
			state := tfsdk.State{Schema: schemaResp.Schema}
			require.False(t, state.Set(ctx, &stateModel).HasError())

			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.NotNil(t, capturedInput)
			require.Equal(t, "vm-123", capturedInput["virtualHost"])
			require.Equal(t, tt.wantHas, capturedInput["hasAntivirus"])
			require.Equal(t, tt.wantType, capturedInput["antivirusType"])
			require.Equal(t, []interface{}{"task-av-1"}, polledTasks)

			var got vmResourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			require.Equal(t, tt.to, got.Antivirus.ValueString())
		})
	}
}

func TestVMSchema_AntivirusDoesNotRequireReplace(t *testing.T) {
	ctx := context.Background()
	r := &vmResource{}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	attribute := schemaResp.Schema.Attributes["antivirus"].(schema.StringAttribute)
	raw := tftypes.NewValue(tftypes.String, "present")
	for _, m := range attribute.PlanModifiers {
		req := planmodifier.StringRequest{
			State:      tfsdk.State{Raw: raw},
			Plan:       tfsdk.Plan{Raw: raw},
			StateValue: types.StringValue("NONE"),
			PlanValue:  types.StringValue("DEFENDER"),
		}
		resp := &planmodifier.StringResponse{}
		m.PlanModifyString(ctx, req, resp)
		require.False(t, resp.RequiresReplace)
	}
}
