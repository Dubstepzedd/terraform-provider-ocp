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

func readNetwork(t *testing.T, subnets []interface{}) (context.Context, *datasource.ReadResponse) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
			"id": "net-1", "name": "example-network", "customer": map[string]interface{}{"id": "cust-1"},
			"core": map[string]interface{}{"region": "SWEDEN"}, "type": "CUSTOMER", "state": "ACTIVE",
			"primarySubnet": map[string]interface{}{"id": "sub-1"},
			"subnetList":    map[string]interface{}{"edges": subnets},
		}}})
	}))
	t.Cleanup(server.Close)

	ctx := context.Background()
	d := &networkDataSource{client: client.New(server.URL, "token", true, false)}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	values["name"] = tftypes.NewValue(tftypes.String, "example-network")
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)
	return ctx, resp
}

func TestNetworkDataSource_MapsTypeStateAndSubnets(t *testing.T) {
	ctx, resp := readNetwork(t, []interface{}{
		map[string]interface{}{"node": map[string]interface{}{"id": "sub-1", "ip": "192.0.2.0", "prefixlen": 24, "gw": "192.0.2.1"}},
		map[string]interface{}{"node": map[string]interface{}{"id": "sub-2", "ip": "198.51.100.0", "prefixlen": 28, "gw": nil}},
	})

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got networkDataSourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "sub-1", got.PrimarySubnetID.ValueString())
	require.Equal(t, "CUSTOMER", got.Type.ValueString())
	require.Equal(t, "ACTIVE", got.State.ValueString())

	var subnets []networkSubnetModel
	require.False(t, got.Subnets.ElementsAs(ctx, &subnets, false).HasError())
	require.Len(t, subnets, 2)
	require.Equal(t, "192.0.2.0", subnets[0].IP.ValueString())
	require.Equal(t, int32(24), subnets[0].PrefixLength.ValueInt32())
	require.Equal(t, "192.0.2.1", subnets[0].Gateway.ValueString())
	require.True(t, subnets[1].Gateway.IsNull(), "a subnet without a gateway is null, not an empty string")
}

func TestNetworkDataSource_RefusesToTruncateSubnets(t *testing.T) {
	subnets := make([]interface{}, 100)
	for i := range subnets {
		subnets[i] = map[string]interface{}{"node": map[string]interface{}{"id": "sub", "ip": "192.0.2.0", "prefixlen": 24, "gw": nil}}
	}

	_, resp := readNetwork(t, subnets)

	require.True(t, resp.Diagnostics.HasError())
}
