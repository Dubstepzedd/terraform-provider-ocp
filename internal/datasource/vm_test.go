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

func TestVMDataSource_SendsTheLookupAndMapsTheAnswer(t *testing.T) {
	tests := []struct {
		name          string
		config        map[string]string
		answer        map[string]interface{}
		wantVariables map[string]interface{}
		check         func(t *testing.T, got vmDataSourceModel)
	}{
		{
			name:   "by id",
			config: map[string]string{"id": "vm-1"},
			answer: map[string]interface{}{
				"id": "vm-1", "hostname": "example-vm", "fullname": "example-vm.example.test", "region": "SWEDEN",
				"cpuCount": 4, "coresPerSocket": 2, "memorySizeGB": 8, "note": "n", "state": "ACTIVE", "powerState": "POWERED_ON",
				"tier": map[string]interface{}{"id": "tier-1"}, "template": map[string]interface{}{"id": "tpl-1"},
				"project": map[string]interface{}{"id": "proj-1"}, "customer": map[string]interface{}{"id": "cust-1"},
				"domain": map[string]interface{}{"id": "dom-1"},
			},
			wantVariables: map[string]interface{}{"filters": map[string]interface{}{"id": map[string]interface{}{"exact": "vm-1"}, "isDeleted": map[string]interface{}{"exact": false}}},
			check: func(t *testing.T, got vmDataSourceModel) {
				require.Equal(t, "vm-1", got.ID.ValueString())
				require.Equal(t, "example-vm", got.Hostname.ValueString())
				require.Equal(t, "example-vm.example.test", got.Fullname.ValueString())
				require.Equal(t, "tier-1", got.TierID.ValueString())
				require.Equal(t, "tpl-1", got.TemplateID.ValueString())
				require.Equal(t, "proj-1", got.ProjectID.ValueString())
				require.Equal(t, "cust-1", got.CustomerID.ValueString())
				require.Equal(t, "dom-1", got.DomainID.ValueString())
				require.Equal(t, "SWEDEN", got.Region.ValueString())
				require.Equal(t, int32(4), got.CPUCount.ValueInt32())
				require.Equal(t, int32(2), got.CoresPerSocket.ValueInt32())
				require.Equal(t, int32(8), got.MemorySizeGB.ValueInt32())
				require.Equal(t, "n", got.Note.ValueString())
				require.Equal(t, "ACTIVE", got.State.ValueString())
				require.Equal(t, "POWERED_ON", got.PowerState.ValueString())
			},
		},
		{
			name:   "by hostname, project, customer and domain, when OCP reports no values",
			config: map[string]string{"hostname": "example-vm", "project_id": "proj-1", "customer_id": "cust-1", "domain_id": "dom-1"},
			answer: map[string]interface{}{
				"id": "vm-2", "hostname": "example-vm", "fullname": "example-vm.example.test", "region": nil,
				"cpuCount": nil, "coresPerSocket": nil, "memorySizeGB": nil, "note": nil, "state": "ACTIVE", "powerState": "UNKNOWN",
				"tier": map[string]interface{}{"id": "tier-1"}, "template": nil,
				"project": map[string]interface{}{"id": "proj-1"}, "customer": map[string]interface{}{"id": "cust-1"}, "domain": nil,
			},
			wantVariables: map[string]interface{}{"filters": map[string]interface{}{
				"hostname":  map[string]interface{}{"exact": "example-vm"},
				"isDeleted": map[string]interface{}{"exact": false},
				"project":   map[string]interface{}{"id": map[string]interface{}{"exact": "proj-1"}},
				"customer":  map[string]interface{}{"id": map[string]interface{}{"exact": "cust-1"}},
				"domain":    map[string]interface{}{"id": map[string]interface{}{"exact": "dom-1"}},
			}},
			check: func(t *testing.T, got vmDataSourceModel) {
				require.Equal(t, "vm-2", got.ID.ValueString())
				require.True(t, got.TemplateID.IsNull(), "no template is null, not an empty string")
				require.True(t, got.DomainID.IsNull(), "no domain is null, not an empty string")
				require.True(t, got.CPUCount.IsNull(), "an unreported count is null, not 0")
				require.True(t, got.MemorySizeGB.IsNull())
				require.True(t, got.Region.IsNull())
				require.True(t, got.Note.IsNull())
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
			d := &vmDataSource{client: client.New(server.URL, "token", true, false)}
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
			var got vmDataSourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			tc.check(t, got)
		})
	}
}
