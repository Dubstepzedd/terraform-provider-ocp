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

func vmsPage(hasNext bool, endCursor interface{}, ids ...string) map[string]interface{} {
	edges := []interface{}{}
	for _, id := range ids {
		edges = append(edges, map[string]interface{}{"node": map[string]interface{}{
			"id": id, "hostname": "host-" + id, "fullname": "host-" + id + ".example.test",
		}})
	}
	return map[string]interface{}{
		"pageInfo": map[string]interface{}{"hasNextPage": hasNext, "endCursor": endCursor},
		"edges":    edges,
	}
}

func TestVMsDataSource_ReadsEveryPage(t *testing.T) {
	tests := []struct {
		name      string
		pages     []map[string]interface{}
		wantIDs   []string
		wantAfter []interface{}
		wantErr   bool
	}{
		{
			name:      "follows the cursor to the last page",
			pages:     []map[string]interface{}{vmsPage(true, "cursor-1", "vm-1", "vm-2"), vmsPage(false, "cursor-2", "vm-3")},
			wantIDs:   []string{"vm-1", "vm-2", "vm-3"},
			wantAfter: []interface{}{nil, "cursor-1"},
		},
		{
			name:      "returns an empty list, not null, when nothing matches",
			pages:     []map[string]interface{}{vmsPage(false, nil)},
			wantAfter: []interface{}{nil},
		},
		{
			name:      "stops with an error when two pages share a cursor",
			pages:     []map[string]interface{}{vmsPage(true, "cursor-1", "vm-1"), vmsPage(true, "cursor-1", "vm-2")},
			wantAfter: []interface{}{nil, "cursor-1"},
			wantErr:   true,
		},
		{
			name:      "stops with an error when another page is reported without a cursor",
			pages:     []map[string]interface{}{vmsPage(true, nil, "vm-1"), vmsPage(false, nil, "vm-2")},
			wantAfter: []interface{}{nil},
			wantErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests []map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req client.GQLRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				require.Contains(t, req.Query, "after: $after")
				page := tc.pages[len(requests)]
				requests = append(requests, req.Variables)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": page}})
			}))
			defer server.Close()

			ctx := context.Background()
			d := &vmsDataSource{client: client.New(server.URL, "token", true, false)}
			var schemaResp datasource.SchemaResponse
			d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)

			values := map[string]tftypes.Value{}
			for name, attrType := range objType.AttributeTypes {
				values[name] = tftypes.NewValue(attrType, nil)
			}
			values["project_id"] = tftypes.NewValue(tftypes.String, "proj-1")
			cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

			d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

			require.Equal(t, tc.wantErr, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Len(t, requests, len(tc.wantAfter))
			wantFilters := map[string]interface{}{"isDeleted": map[string]interface{}{"exact": false}, "project": map[string]interface{}{"id": map[string]interface{}{"exact": "proj-1"}}}
			for i, after := range tc.wantAfter {
				require.Equal(t, wantFilters, requests[i]["filters"])
				require.Equal(t, after, requests[i]["after"])
			}
			if tc.wantErr {
				return
			}
			var got vmsDataSourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			var gotIDs []string
			for _, vm := range got.VMs {
				gotIDs = append(gotIDs, vm.ID.ValueString())
			}
			require.Equal(t, tc.wantIDs, gotIDs)
			require.NotNil(t, got.VMs)
			if len(got.VMs) > 2 {
				require.Equal(t, "host-vm-3", got.VMs[2].Hostname.ValueString())
				require.Equal(t, "host-vm-3.example.test", got.VMs[2].Fullname.ValueString())
			}
		})
	}
}
