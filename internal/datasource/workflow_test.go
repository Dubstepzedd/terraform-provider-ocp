// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestWorkflowDataSource_SendsTheLookupAndMapsTheAnswer(t *testing.T) {
	tests := []struct {
		name          string
		config        map[string]string
		answer        map[string]interface{}
		wantVariables map[string]interface{}
		check         func(t *testing.T, got workflowDataSourceModel)
	}{
		{
			name:   "by name and customer",
			config: map[string]string{"name": "example-workflow", "customer_id": "cust-1"},
			answer: map[string]interface{}{
				"id": "wf-1", "name": "example-workflow", "note": "n", "region": "SWEDEN", "osFamily": "LINUX", "managed": "MANAGED",
				"defaultOrder": 5, "isEnabled": true, "isExecutableOnce": false, "isProvisioningOnly": true, "isProvisioningMandatory": false,
				"isDecommissionOnly": false, "isDecommissionMandatory": false, "defaultCanFail": true,
				"params":   map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
				"customer": map[string]interface{}{"id": "cust-1"},
			},
			wantVariables: map[string]interface{}{"filters": map[string]interface{}{
				"name":     map[string]interface{}{"exact": "example-workflow"},
				"customer": map[string]interface{}{"id": map[string]interface{}{"exact": "cust-1"}},
			}},
			check: func(t *testing.T, got workflowDataSourceModel) {
				require.Equal(t, "wf-1", got.ID.ValueString())
				require.Equal(t, "cust-1", got.CustomerID.ValueString())
				require.Equal(t, "LINUX", got.OSFamily.ValueString())
				require.Equal(t, int32(5), got.DefaultOrder.ValueInt32())
				require.True(t, got.IsProvisioningOnly.ValueBool())
				require.False(t, got.IsEnabled.IsNull() || !got.IsEnabled.ValueBool())
				require.True(t, got.DefaultCanFail.ValueBool())
				require.Equal(t, `{"properties":{},"type":"object"}`, got.ParamsJSON.ValueString())
			},
		},
		{
			name:   "by id, when OCP reports no customer and no values",
			config: map[string]string{"id": "wf-2"},
			answer: map[string]interface{}{
				"id": "wf-2", "name": "example-workflow-without-values", "note": nil, "region": nil, "osFamily": nil, "managed": "NONE",
				"defaultOrder": nil, "isEnabled": nil, "isExecutableOnce": nil, "isProvisioningOnly": nil, "isProvisioningMandatory": nil,
				"isDecommissionOnly": nil, "isDecommissionMandatory": nil, "defaultCanFail": nil, "params": nil, "customer": nil,
			},
			wantVariables: map[string]interface{}{"id": "wf-2"},
			check: func(t *testing.T, got workflowDataSourceModel) {
				require.Equal(t, "example-workflow-without-values", got.Name.ValueString())
				require.True(t, got.CustomerID.IsNull(), "no customer is null, not an empty string")
				require.True(t, got.IsEnabled.IsNull(), "an unreported flag is null, not false")
				require.True(t, got.DefaultOrder.IsNull())
				require.True(t, got.Note.IsNull())
				require.True(t, got.ParamsJSON.IsNull(), "no params is null, not an empty string")
				require.Equal(t, "NONE", got.Managed.ValueString())
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var variables map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req client.GQLRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				variables = req.Variables
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": tc.answer}})
			}))
			defer server.Close()

			ctx := context.Background()
			d := &workflowDataSource{client: client.New(server.URL, "token", true, false)}
			var schemaResp datasource.SchemaResponse
			d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)

			values := map[string]tftypes.Value{}
			for name, attrType := range objType.AttributeTypes {
				values[name] = tftypes.NewValue(attrType, nil)
			}
			for name, value := range tc.config {
				values[name] = tftypes.NewValue(tftypes.String, value)
			}
			cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

			d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Equal(t, tc.wantVariables, variables)
			var got workflowDataSourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			tc.check(t, got)
		})
	}
}
