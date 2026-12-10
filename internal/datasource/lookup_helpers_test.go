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

func readLookup(
	t *testing.T,
	ds datasource.DataSourceWithConfigure,
	config map[string]string,
	answer map[string]interface{},
) (map[string]interface{}, tfsdk.State) {
	t.Helper()

	var variables map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req client.GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		variables = req.Variables
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": answer}})
	}))
	t.Cleanup(server.Close)

	ctx := context.Background()
	ds.Configure(ctx, datasource.ConfigureRequest{ProviderData: client.New(server.URL, "token", true, false)}, &datasource.ConfigureResponse{})

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)

	values := map[string]tftypes.Value{}
	for name, attrType := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	for name, value := range config {
		values[name] = tftypes.NewValue(tftypes.String, value)
	}
	cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}

	ds.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	return variables, resp.State
}
