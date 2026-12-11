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

const identityTestFullname = "host.example.local"

type identityFixture struct {
	ctx        context.Context
	srv        tfprotov6.ProviderServer
	vmType     tftypes.Object
	identityTy tftypes.Object
	requests   []map[string]interface{}
}

func newIdentityFixture(t *testing.T, found bool) *identityFixture {
	t.Helper()
	f := &identityFixture{
		ctx:        context.Background(),
		srv:        providerserver.NewProtocol6(New("test")())(),
		identityTy: tftypes.Object{AttributeTypes: map[string]tftypes.Type{"fullname": tftypes.String}},
	}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Operation string                 `json:"operationName"`
			Variables map[string]interface{} `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		f.requests = append(f.requests, map[string]interface{}{"operation": body.Operation, "variables": body.Variables})

		w.Header().Set("Content-Type", "application/json")
		switch {
		case body.Operation == "find" && !found:
			_, _ = w.Write([]byte(`{"data": {"data": null}}`))
		case body.Operation == "find":
			_, _ = w.Write([]byte(`{"data": {"data": {"id": "vm-42", "fullname": "` + identityTestFullname + `"}}}`))
		default:
			_, _ = w.Write([]byte(`{"data": {"data": {"id": "vm-42", "hostname": "host", "fullname": "` + identityTestFullname + `",
				"localDiskList": {"edges": []}, "networkInterfaceList": [], "tagList": {"edges": []}, "ipAddressList": {"edges": []}}}}`))
		}
	}))
	t.Cleanup(api.Close)
	t.Setenv("OCP_TOKEN", "test-token")

	schemaResp, err := f.srv.GetProviderSchema(f.ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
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

func (f *identityFixture) identity(t *testing.T, fullname string) *tfprotov6.ResourceIdentityData {
	t.Helper()
	d, err := tfprotov6.NewDynamicValue(f.identityTy, tftypes.NewValue(f.identityTy, map[string]tftypes.Value{
		"fullname": tftypes.NewValue(tftypes.String, fullname),
	}))
	require.NoError(t, err)
	return &tfprotov6.ResourceIdentityData{IdentityData: &d}
}

func (f *identityFixture) fullnameOf(t *testing.T, identity *tfprotov6.ResourceIdentityData) string {
	t.Helper()
	require.NotNil(t, identity, "the provider must return identity data")
	raw, err := identity.IdentityData.Unmarshal(f.identityTy)
	require.NoError(t, err)
	var fields map[string]tftypes.Value
	require.NoError(t, raw.As(&fields))
	var fullname string
	require.NoError(t, fields["fullname"].As(&fullname))
	return fullname
}

func TestVMImport_ByIdentityResolvesFullname(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		f := newIdentityFixture(t, true)

		resp, err := f.srv.ImportResourceState(f.ctx, &tfprotov6.ImportResourceStateRequest{
			TypeName: "ocp_vm", Identity: f.identity(t, identityTestFullname),
		})
		require.NoError(t, err)
		require.Empty(t, resp.Diagnostics)
		require.Len(t, resp.ImportedResources, 1)

		imported := resp.ImportedResources[0]
		state, err := imported.State.Unmarshal(f.vmType)
		require.NoError(t, err)
		var fields map[string]tftypes.Value
		require.NoError(t, state.As(&fields))
		var id string
		require.NoError(t, fields["id"].As(&id))
		require.Equal(t, "vm-42", id)
		require.Equal(t, identityTestFullname, f.fullnameOf(t, imported.Identity))

		require.Len(t, f.requests, 1)
		require.Equal(t, map[string]interface{}{
			"operation": "find",
			"variables": map[string]interface{}{"filters": map[string]interface{}{"fullname": map[string]interface{}{"exact": identityTestFullname}}},
		}, f.requests[0])
	})

	t.Run("not found", func(t *testing.T) {
		f := newIdentityFixture(t, false)

		resp, err := f.srv.ImportResourceState(f.ctx, &tfprotov6.ImportResourceStateRequest{
			TypeName: "ocp_vm", Identity: f.identity(t, identityTestFullname),
		})
		require.NoError(t, err)
		require.Len(t, resp.Diagnostics, 1)
		require.Contains(t, resp.Diagnostics[0].Detail, identityTestFullname)
	})
}

func TestVMRead_ReturnsIdentity(t *testing.T) {
	f := newIdentityFixture(t, true)

	current, err := tfprotov6.NewDynamicValue(f.vmType, probeVM(f.vmType, 0, nil, nil))
	require.NoError(t, err)
	resp, err := f.srv.ReadResource(f.ctx, &tfprotov6.ReadResourceRequest{TypeName: "ocp_vm", CurrentState: &current})
	require.NoError(t, err)
	require.Empty(t, resp.Diagnostics)
	require.Equal(t, identityTestFullname, f.fullnameOf(t, resp.NewIdentity))
}
