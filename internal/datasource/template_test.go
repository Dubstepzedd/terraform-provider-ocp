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

func TestTemplateDataSource_MapsMinimumsAndOSName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req client.GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
			"id": "tpl-1", "name": "example-template",
			"minimumOsDiskSizeGB": 40, "minimumCpuCount": 2, "minimumMemorySizeMB": 4096,
			"os": map[string]interface{}{"name": "Example Linux 9"},
		}}})
	}))
	defer server.Close()

	ctx := context.Background()
	d := &templateDataSource{client: client.New(server.URL, "token", true, false)}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	values["name"] = tftypes.NewValue(tftypes.String, "example-template")
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got templateDataSourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "tpl-1", got.ID.ValueString())
	require.Equal(t, int32(40), got.MinimumOSDiskSizeGB.ValueInt32())
	require.Equal(t, int32(2), got.MinimumCPUCount.ValueInt32())
	require.Equal(t, int32(4096), got.MinimumMemorySizeMB.ValueInt32())
	require.Equal(t, "Example Linux 9", got.OSName.ValueString())
}
