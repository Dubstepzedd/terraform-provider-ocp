// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

type vmListFixture struct {
	ctx      context.Context
	srv      tfprotov6.ProviderServerWithListResource
	listType tftypes.Object
	vmType   tftypes.Object
	idType   tftypes.Object
	requests []map[string]interface{}
}

func newVMListFixture(t *testing.T) *vmListFixture {
	t.Helper()
	f := &vmListFixture{ctx: context.Background()}
	f.srv = providerserver.NewProtocol6(New("test")())().(tfprotov6.ProviderServerWithListResource)
	f.idType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"fullname": tftypes.String}}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Operation string                 `json:"operationName"`
			Variables map[string]interface{} `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		f.requests = append(f.requests, map[string]interface{}{"operation": body.Operation, "variables": body.Variables})

		w.Header().Set("Content-Type", "application/json")
		switch {
		case body.Operation == "list" && body.Variables["after"] == nil:
			_, _ = w.Write([]byte(`{"data": {"data": {"pageInfo": {"hasNextPage": true, "endCursor": "cursor-1"},
				"edges": [{"node": {"id": "vm-1", "fullname": "one.example.local"}}, {"node": {"id": "vm-2", "fullname": "two.example.local"}}]}}}`))
		case body.Operation == "list":
			_, _ = w.Write([]byte(`{"data": {"data": {"pageInfo": {"hasNextPage": false, "endCursor": "cursor-2"},
				"edges": [{"node": {"id": "vm-3", "fullname": "three.example.local"}}]}}}`))
		default:
			_, _ = w.Write([]byte(`{"data": {"data": {"id": "vm-1", "hostname": "one", "fullname": "one.example.local",
				"localDiskList": {"edges": []}, "networkInterfaceList": [], "tagList": {"edges": []}, "ipAddressList": {"edges": []}}}}`))
		}
	}))
	t.Cleanup(api.Close)
	t.Setenv("OCP_TOKEN", "test-token")

	schemaResp, err := f.srv.GetProviderSchema(f.ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	f.listType = schemaResp.ListResourceSchemas["ocp_vm"].ValueType().(tftypes.Object)
	f.vmType = schemaResp.ResourceSchemas["ocp_vm"].ValueType().(tftypes.Object)

	providerTy := schemaResp.Provider.ValueType().(tftypes.Object)
	config, err := tfprotov6.NewDynamicValue(providerTy, probeObj(providerTy, map[string]tftypes.Value{
		"endpoint": tftypes.NewValue(tftypes.String, api.URL),
	}))
	require.NoError(t, err)
	configured, err := f.srv.ConfigureProvider(f.ctx, &tfprotov6.ConfigureProviderRequest{Config: &config})
	require.NoError(t, err)
	require.Empty(t, configured.Diagnostics)
	return f
}

func (f *vmListFixture) config(t *testing.T, vals map[string]string) *tfprotov6.DynamicValue {
	t.Helper()
	tfVals := map[string]tftypes.Value{}
	for k, v := range vals {
		tfVals[k] = tftypes.NewValue(tftypes.String, v)
	}
	d, err := tfprotov6.NewDynamicValue(f.listType, probeObj(f.listType, tfVals))
	require.NoError(t, err)
	return &d
}

func (f *vmListFixture) list(t *testing.T, req *tfprotov6.ListResourceRequest) []tfprotov6.ListResourceResult {
	t.Helper()
	req.TypeName = "ocp_vm"
	stream, err := f.srv.ListResource(f.ctx, req)
	require.NoError(t, err)
	var results []tfprotov6.ListResourceResult
	for result := range stream.Results {
		results = append(results, result)
	}
	return results
}

func (f *vmListFixture) fullnameOf(t *testing.T, result tfprotov6.ListResourceResult) string {
	t.Helper()
	require.NotNil(t, result.Identity)
	raw, err := result.Identity.IdentityData.Unmarshal(f.idType)
	require.NoError(t, err)
	var fields map[string]tftypes.Value
	require.NoError(t, raw.As(&fields))
	var fullname string
	require.NoError(t, fields["fullname"].As(&fullname))
	return fullname
}

func TestVMList_FollowsPagesAndReturnsIdentities(t *testing.T) {
	f := newVMListFixture(t)

	results := f.list(t, &tfprotov6.ListResourceRequest{Config: f.config(t, map[string]string{"project_id": "proj-1"})})

	var names []string
	for _, result := range results {
		require.Empty(t, result.Diagnostics)
		require.Equal(t, f.fullnameOf(t, result), result.DisplayName)
		names = append(names, result.DisplayName)
	}
	require.Equal(t, []string{"one.example.local", "two.example.local", "three.example.local"}, names)

	filters := map[string]interface{}{"project": map[string]interface{}{"id": map[string]interface{}{"exact": "proj-1"}}}
	require.Equal(t, []map[string]interface{}{
		{"operation": "list", "variables": map[string]interface{}{"filters": filters}},
		{"operation": "list", "variables": map[string]interface{}{"filters": filters, "after": "cursor-1"}},
	}, f.requests)
}

func TestVMList_IncludeResourceReturnsSeededState(t *testing.T) {
	f := newVMListFixture(t)

	results := f.list(t, &tfprotov6.ListResourceRequest{
		Config: f.config(t, map[string]string{"project_id": "proj-1"}), IncludeResource: true, Limit: 1,
	})

	require.Len(t, results, 1)
	require.Empty(t, results[0].Diagnostics)
	state, err := results[0].Resource.Unmarshal(f.vmType)
	require.NoError(t, err)
	var fields map[string]tftypes.Value
	require.NoError(t, state.As(&fields))
	var id string
	require.NoError(t, fields["id"].As(&id))
	require.Equal(t, "vm-1", id)
	var awaitDeletion bool
	require.NoError(t, fields["await_deletion_task"].As(&awaitDeletion))
	require.True(t, awaitDeletion)
	require.False(t, fields["timeouts"].IsNull())
	require.Len(t, f.requests, 2)
	require.Equal(t, "get", f.requests[1]["operation"])
}

func TestVMList_RequiresAFilter(t *testing.T) {
	f := newVMListFixture(t)
	config := f.config(t, nil)

	validated, err := f.srv.ValidateListResourceConfig(f.ctx, &tfprotov6.ValidateListResourceConfigRequest{TypeName: "ocp_vm", Config: config})
	require.NoError(t, err)
	require.Len(t, validated.Diagnostics, 1)
	require.Contains(t, validated.Diagnostics[0].Detail, "project_id")

	results := f.list(t, &tfprotov6.ListResourceRequest{Config: config})
	require.Len(t, results, 1)
	require.Len(t, results[0].Diagnostics, 1)
	require.Contains(t, results[0].Diagnostics[0].Detail, "project_id")
	require.Empty(t, f.requests)
}
