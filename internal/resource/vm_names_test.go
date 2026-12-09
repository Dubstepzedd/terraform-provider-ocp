// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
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

func TestVMIntoModel_ResolvesNamesNextToIDs(t *testing.T) {
	vm := vmResourceModel{NICS: emptyList(t, nicObjectType), Disks: emptyList(t, diskObjectType), Tags: types.SetNull(types.StringType)}
	diags := vm.intoModel(context.Background(), mustVMGQL(t, vmGQLFixture))
	require.False(t, diags.HasError(), diags)

	require.Equal(t, "Customer One", vm.CustomerName.ValueString())
	require.Equal(t, "one.example.local", vm.DomainName.ValueString())
	require.Equal(t, "PROJECT_ONE", vm.ProjectName.ValueString())
	require.Equal(t, "template-one", vm.TemplateName.ValueString())
	require.Equal(t, "Bronze", vm.TierName.ValueString())

	var nics []nicModel
	require.False(t, vm.NICS.ElementsAs(context.Background(), &nics, false).HasError())
	require.Len(t, nics, 1)
	require.Equal(t, "NETWORK_ONE", nics[0].NetworkName.ValueString())
}

func TestVMSchema_ResolvedNamesStayKnownOnInPlaceUpdates(t *testing.T) {
	var resp resource.SchemaResponse
	(&vmResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)

	names := map[string]schema.StringAttribute{}
	for _, name := range []string{"customer_name", "domain_name", "project_name", "template_name", "tier_name"} {
		names[name] = resp.Schema.Attributes[name].(schema.StringAttribute)
	}
	names["nics.network_name"] = resp.Schema.Attributes["nics"].(schema.ListNestedAttribute).NestedObject.Attributes["network_name"].(schema.StringAttribute)

	for name, attribute := range names {
		t.Run(name, func(t *testing.T) {
			existing := tftypes.NewValue(tftypes.String, "existing resource")
			req := planmodifier.StringRequest{
				State:       tfsdk.State{Raw: existing},
				Plan:        tfsdk.Plan{Raw: existing},
				StateValue:  types.StringValue("known"),
				PlanValue:   types.StringUnknown(),
				ConfigValue: types.StringNull(),
			}
			planned := &planmodifier.StringResponse{PlanValue: req.PlanValue}
			for _, modifier := range attribute.PlanModifiers {
				modifier.PlanModifyString(context.Background(), req, planned)
			}
			require.Equal(t, "known", planned.PlanValue.ValueString(), "Terraform would show %s as known after apply on every update", name)
		})
	}
}

func newNameLookupServer(t *testing.T, names map[string]string, fail bool) (*client.OCPClient, func() []map[string]interface{}, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var calls []map[string]interface{}
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string                 `json:"query"`
			Variables map[string]interface{} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		calls = append(calls, req.Variables)
		queries = append(queries, req.Query)
		mu.Unlock()
		if fail {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"errors": []map[string]string{{"message": "boom"}}})
			return
		}
		data := map[string]interface{}{}
		for i := 0; i < len(req.Variables); i++ {
			id, _ := req.Variables[fmt.Sprintf("id%d", i)].(string)
			data[fmt.Sprintf("a%d", i)] = map[string]string{"name": names[id]}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))
	t.Cleanup(server.Close)
	recordedQueries := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return queries
	}
	return client.New(server.URL, "token", true, false), func() []map[string]interface{} {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}, recordedQueries
}

func modifyVMPlan(t *testing.T, c *client.OCPClient, prior *vmResourceModel, planned vmResourceModel) (*resource.ModifyPlanResponse, vmResourceModel) {
	t.Helper()
	ctx := context.Background()
	r := &vmResource{client: c}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planned).HasError())
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
	if prior != nil {
		require.False(t, state.Set(ctx, prior).HasError())
	}

	resp := &resource.ModifyPlanResponse{Plan: plan}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: plan, State: state}, resp)

	var result vmResourceModel
	require.False(t, resp.Plan.Get(ctx, &result).HasError())
	return resp, result
}

func vmWithNames(t *testing.T, tierID string, name func(id string) types.String, networks ...string) vmResourceModel {
	t.Helper()
	nics := make([]nicModel, len(networks))
	for i, network := range networks {
		nics[i] = nicModel{
			NetworkID:   types.StringValue(network),
			NetworkName: name(network),
			IPv4:        types.ListNull(ipv4ObjectType),
			IPv6:        types.SetNull(types.StringType),
		}
	}
	nicList, diags := types.ListValueFrom(context.Background(), nicObjectType, nics)
	require.False(t, diags.HasError())
	return vmResourceModel{
		ID:           types.StringValue("vm-1"),
		CustomerID:   types.StringValue("c1"),
		CustomerName: name("c1"),
		DomainID:     types.StringValue("d1"),
		DomainName:   name("d1"),
		ProjectID:    types.StringValue("p1"),
		ProjectName:  name("p1"),
		TemplateID:   types.StringValue("tpl1"),
		TemplateName: name("tpl1"),
		TierID:       types.StringValue(tierID),
		TierName:     name(tierID),
		NICS:         nicList,
		Disks:        emptyList(t, diskObjectType),
		Tags:         types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(time.Minute),
			Read:   timetypes.NewGoDurationValue(time.Minute),
			Update: timetypes.NewGoDurationValue(time.Minute),
			Delete: timetypes.NewGoDurationValue(time.Minute),
		},
	}
}

func TestVMModifyPlan_ResolvesNamesOfANewVMInOneRequest(t *testing.T) {
	names := map[string]string{"c1": "Customer One", "d1": "one.example.local", "p1": "PROJECT_ONE", "tpl1": "template-one", "t1": "Bronze", "n1": "NETWORK_ONE", "n2": "NETWORK_TWO"}
	c, calls, queries := newNameLookupServer(t, names, false)
	unknown := func(string) types.String { return types.StringUnknown() }

	resp, planned := modifyVMPlan(t, c, nil, vmWithNames(t, "t1", unknown, "n1", "n2"))

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, "Customer One", planned.CustomerName.ValueString())
	require.Equal(t, "one.example.local", planned.DomainName.ValueString())
	require.Equal(t, "PROJECT_ONE", planned.ProjectName.ValueString())
	require.Equal(t, "template-one", planned.TemplateName.ValueString())
	require.Equal(t, "Bronze", planned.TierName.ValueString())
	var nics []nicModel
	require.False(t, planned.NICS.ElementsAs(context.Background(), &nics, false).HasError())
	require.Equal(t, "NETWORK_ONE", nics[0].NetworkName.ValueString())
	require.Equal(t, "NETWORK_TWO", nics[1].NetworkName.ValueString())
	require.Len(t, calls(), 1, "all names are looked up in one request")
	for i, kind := range []string{"customer", "domain", "project", "template", "tier", "network", "network"} {
		require.Contains(t, queries()[0], fmt.Sprintf("a%d: %s(id: $id%d)", i, kind, i), "each id is looked up as its own kind of object")
	}
}

func TestVMModifyPlan_ReplacedIDGetsItsOwnNameAndOthersAreNotLookedUp(t *testing.T) {
	known := map[string]string{"c1": "Customer One", "d1": "one.example.local", "p1": "PROJECT_ONE", "tpl1": "template-one", "t1": "Bronze", "n1": "NETWORK_ONE"}
	c, calls, queries := newNameLookupServer(t, map[string]string{"t2": "Gold"}, false)
	prior := vmWithNames(t, "t1", func(id string) types.String { return types.StringValue(known[id]) }, "n1")
	carriedOver := func(id string) types.String {
		if id == "t2" {
			return types.StringValue("Bronze")
		}
		return types.StringValue(known[id])
	}

	resp, planned := modifyVMPlan(t, c, &prior, vmWithNames(t, "t2", carriedOver, "n1"))

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, "Gold", planned.TierName.ValueString(), "the new tier's name, not the one carried over from state")
	require.Equal(t, "Customer One", planned.CustomerName.ValueString())
	require.Len(t, calls(), 1)
	require.Equal(t, map[string]interface{}{"id0": "t2"}, calls()[0], "only the changed id is looked up")
	require.Contains(t, queries()[0], "a0: tier(id: $id0)")
}

func TestVMModifyPlan_FailedLookupDoesNotKeepAStaleName(t *testing.T) {
	known := map[string]string{"c1": "Customer One", "d1": "one.example.local", "p1": "PROJECT_ONE", "tpl1": "template-one", "t1": "Bronze", "n1": "NETWORK_ONE"}
	c, _, _ := newNameLookupServer(t, nil, true)
	prior := vmWithNames(t, "t1", func(id string) types.String { return types.StringValue(known[id]) }, "n1")
	carriedOver := func(id string) types.String {
		if id == "t2" {
			return types.StringValue("Bronze")
		}
		return types.StringValue(known[id])
	}

	resp, planned := modifyVMPlan(t, c, &prior, vmWithNames(t, "t2", carriedOver, "n1"))

	require.False(t, resp.Diagnostics.HasError(), "a failed lookup must not fail the plan")
	require.Len(t, resp.Diagnostics.Warnings(), 1)
	require.True(t, planned.TierName.IsUnknown(), "the old tier's name must not survive a changed tier_id")
	require.Equal(t, "Customer One", planned.CustomerName.ValueString())
}
