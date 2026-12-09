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

func TestProjectDataSource_ReturnsWhatTheSeparationPodAllows(t *testing.T) {
	list := func(ids ...string) map[string]interface{} {
		edges := make([]interface{}, len(ids))
		for i, id := range ids {
			edges[i] = map[string]interface{}{"node": map[string]interface{}{"id": id}}
		}
		return map[string]interface{}{"edges": edges}
	}
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req client.GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		query = req.Query
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
			"id": "proj-1", "name": "PROJECT_ONE", "note": "n", "customer": map[string]interface{}{"id": "cust-1"},
			"separationPod": map[string]interface{}{
				"id":          "pod-1",
				"networkList": list("net-1", "net-2"),
				"domainList":  list("dom-1"),
				"tierList":    list("tier-1", "tier-2", "tier-3"),
			},
		}}})
	}))
	defer server.Close()

	ctx := context.Background()
	d := &projectDataSource{client: client.New(server.URL, "token", true, false)}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)

	values := map[string]tftypes.Value{}
	for name, attrType := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	values["name"] = tftypes.NewValue(tftypes.String, "PROJECT_ONE")
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got projectDataSourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	var networks, domains, tiers []string
	require.False(t, got.NetworkIDs.ElementsAs(ctx, &networks, false).HasError())
	require.False(t, got.DomainIDs.ElementsAs(ctx, &domains, false).HasError())
	require.False(t, got.TierIDs.ElementsAs(ctx, &tiers, false).HasError())
	require.ElementsMatch(t, []string{"net-1", "net-2"}, networks)
	require.ElementsMatch(t, []string{"dom-1"}, domains)
	require.ElementsMatch(t, []string{"tier-1", "tier-2", "tier-3"}, tiers)
	require.Equal(t, "pod-1", got.SeparationPodID.ValueString())
	for _, requested := range []string{"networkList(", "domainList(", "tierList("} {
		require.Contains(t, query, requested, "the query must ask for every list the data source returns")
	}
}
