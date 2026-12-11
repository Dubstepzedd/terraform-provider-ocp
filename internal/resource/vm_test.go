// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestVMCreate_SendsExplicitNICIPv4(t *testing.T) {
	var capturedInput map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if gqlReq.Operation == "create" {
			capturedInput = gqlReq.Variables["input"].(map[string]interface{})
			resp := map[string]interface{}{
				"data": map[string]interface{}{
					"data": map[string]interface{}{
						"__typename": "VirtualHostCreated",
						"virtualHost": map[string]interface{}{
							"id":                   "vm-123",
							"name":                 "test-vm",
							"customer":             map[string]interface{}{"id": "cust-123"},
							"dataProtectionPolicy": map[string]interface{}{"id": "dpp-123"},
							"domain":               map[string]interface{}{"id": "dom-123"},
							"project":              map[string]interface{}{"id": "proj-123"},
							"template":             map[string]interface{}{"id": "temp-123"},
							"tier":                 map[string]interface{}{"id": "tier-123"},
							"tags":                 map[string]interface{}{"getNodes": []interface{}{}},
							"networkInterfaceList": []interface{}{
								map[string]interface{}{
									"id":            "nic-123",
									"label":         "nic-0",
									"network":       map[string]interface{}{"id": "net-123"},
									"ipv4Addresses": []interface{}{map[string]interface{}{"IP": "192.168.1.50"}},
									"ipv6Addresses": []interface{}{},
								},
							},
							"ipAddressList": map[string]interface{}{
								"getNodes": []interface{}{
									map[string]interface{}{
										"id":      "ip-123",
										"IP":      "192.168.1.50",
										"network": map[string]interface{}{"id": "net-123"},
									},
								},
							},
							"disks": map[string]interface{}{
								"getNodes": []interface{}{},
							},
						},
						"taskExecution": map[string]interface{}{
							"id": "task-123",
						},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		if gqlReq.Variables["id"] != nil {
			resp := map[string]interface{}{
				"data": map[string]interface{}{
					"taskExecution": map[string]interface{}{
						"id":    "task-123",
						"state": "SUCCESS",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		// Read / Get response
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"data": map[string]interface{}{
					"id":                   "vm-123",
					"name":                 "test-vm",
					"customer":             map[string]interface{}{"id": "cust-123"},
					"dataProtectionPolicy": map[string]interface{}{"id": "dpp-123"},
					"domain":               map[string]interface{}{"id": "dom-123"},
					"project":              map[string]interface{}{"id": "proj-123"},
					"template":             map[string]interface{}{"id": "temp-123"},
					"tier":                 map[string]interface{}{"id": "tier-123"},
					"tags":                 map[string]interface{}{"getNodes": []interface{}{}},
					"networkInterfaceList": []interface{}{
						map[string]interface{}{
							"id":            "nic-123",
							"label":         "nic-0",
							"network":       map[string]interface{}{"id": "net-123"},
							"ipv4Addresses": []interface{}{map[string]interface{}{"IP": "192.168.1.50"}},
							"ipv6Addresses": []interface{}{},
						},
					},
					"ipAddressList": map[string]interface{}{
						"getNodes": []interface{}{
							map[string]interface{}{
								"id":      "ip-123",
								"IP":      "192.168.1.50",
								"network": map[string]interface{}{"id": "net-123"},
							},
						},
					},
					"disks": map[string]interface{}{
						"getNodes": []interface{}{},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	ocpClient := client.New(server.URL, "dummy-token", false, false)
	r := &vmResource{client: ocpClient}

	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schemaObj := schemaResp.Schema

	ipv4Val, diags := types.ObjectValue(ipv4ObjectType.AttrTypes, map[string]attr.Value{
		"id": types.StringNull(),
		"ip": types.StringValue("192.168.1.50"),
	})
	require.False(t, diags.HasError(), diags)
	ipv4List, diags := types.ListValue(ipv4ObjectType, []attr.Value{ipv4Val})
	require.False(t, diags.HasError(), diags)

	nicVal, diags := types.ObjectValue(nicObjectType.AttrTypes, map[string]attr.Value{
		"id":                     types.StringNull(),
		"network_id":             types.StringValue("net-123"),
		"default_gateway_ip":     types.StringNull(),
		"label":                  types.StringNull(),
		"ipv4":                   ipv4List,
		"ipv6":                   types.SetNull(types.StringType),
		"auto_assign_ip":         types.BoolValue(false),
		"use_as_default_gateway": types.BoolValue(true),
	})
	require.False(t, diags.HasError(), diags)
	nicsList, diags := types.ListValue(nicObjectType, []attr.Value{nicVal})
	require.False(t, diags.HasError(), diags)

	model := vmResourceModel{
		CustomerID:             types.StringValue("cust-123"),
		DataProtectionPolicyID: types.StringValue("dpp-123"),
		DomainID:               types.StringValue("dom-123"),
		ProjectID:              types.StringValue("proj-123"),
		TemplateID:             types.StringValue("temp-123"),
		TierID:                 types.StringValue("tier-123"),
		Hostname:               types.StringValue("test-vm"),
		Antivirus:              types.StringValue("NONE"),
		ClusterType:            types.StringValue("STANDARD"),
		CoresPerSocket:         types.Int32Value(1),
		CpuCount:               types.Int32Value(1),
		MemorySizeGB:           types.Int32Value(4),
		NICS:                   nicsList,
		Disks:                  types.ListNull(diskObjectType),
		Tags:                   types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(30 * time.Minute),
			Read:   timetypes.NewGoDurationValue(30 * time.Minute),
			Update: timetypes.NewGoDurationValue(30 * time.Minute),
			Delete: timetypes.NewGoDurationValue(30 * time.Minute),
		},
	}

	plan := tfsdk.Plan{Schema: schemaObj}
	req := resource.CreateRequest{Plan: plan}
	_ = req.Plan.Set(ctx, &model)

	resp := &resource.CreateResponse{
		State: tfsdk.State{Schema: schemaObj},
	}
	r.Create(ctx, req, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.NotNil(t, capturedInput)

	interfaceList, ok := capturedInput["interfaceList"].([]interface{})
	require.True(t, ok)
	require.Len(t, interfaceList, 1)

	nic0 := interfaceList[0].(map[string]interface{})
	ipListVal, ok := nic0["ipList"]
	require.True(t, ok)

	ipListSlice, ok := ipListVal.([]interface{})
	if ok {
		require.Len(t, ipListSlice, 1)
		require.Equal(t, "192.168.1.50", ipListSlice[0].(string))
	} else {
		ipListStringSlice, ok := ipListVal.([]string)
		require.True(t, ok)
		require.Len(t, ipListStringSlice, 1)
		require.Equal(t, "192.168.1.50", ipListStringSlice[0])
	}
}

func TestVMUpdate_SendsCoresPerSocketOnResize(t *testing.T) {
	var capturedInput map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		if gqlReq.Operation == "resize" {
			capturedInput = gqlReq.Variables["input"].(map[string]interface{})
			resp := map[string]interface{}{
				"data": map[string]interface{}{
					"data": map[string]interface{}{
						"__typename": "TaskExecutionNode",
						"id":         "task-resize-123",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		if gqlReq.Variables["id"] != nil {
			resp := map[string]interface{}{
				"data": map[string]interface{}{
					"taskExecution": map[string]interface{}{
						"id":    "task-resize-123",
						"state": "SUCCESS",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}

		// Read / Get response
		resp := map[string]interface{}{
			"data": map[string]interface{}{
				"data": map[string]interface{}{
					"id":                   "vm-123",
					"name":                 "test-vm",
					"customer":             map[string]interface{}{"id": "cust-123"},
					"dataProtectionPolicy": map[string]interface{}{"id": "dpp-123"},
					"domain":               map[string]interface{}{"id": "dom-123"},
					"project":              map[string]interface{}{"id": "proj-123"},
					"template":             map[string]interface{}{"id": "temp-123"},
					"tier":                 map[string]interface{}{"id": "tier-123"},
					"tags":                 map[string]interface{}{"getNodes": []interface{}{}},
					"networkInterfaceList": []interface{}{},
					"ipAddressList": map[string]interface{}{
						"getNodes": []interface{}{},
					},
					"disks": map[string]interface{}{
						"getNodes": []interface{}{},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	ocpClient := client.New(server.URL, "dummy-token", false, false)
	r := &vmResource{client: ocpClient}

	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schemaObj := schemaResp.Schema

	// Initial State: 1 CPU, 1 Core per socket
	stateModel := vmResourceModel{
		ID:                     types.StringValue("vm-123"),
		CustomerID:             types.StringValue("cust-123"),
		DataProtectionPolicyID: types.StringValue("dpp-123"),
		DomainID:               types.StringValue("dom-123"),
		ProjectID:              types.StringValue("proj-123"),
		TemplateID:             types.StringValue("temp-123"),
		TierID:                 types.StringValue("tier-123"),
		Hostname:               types.StringValue("test-vm"),
		Antivirus:              types.StringValue("NONE"),
		ClusterType:            types.StringValue("STANDARD"),
		CoresPerSocket:         types.Int32Value(1),
		CpuCount:               types.Int32Value(1),
		MemorySizeGB:           types.Int32Value(4),
		NICS:                   types.ListNull(nicObjectType),
		Disks:                  types.ListNull(diskObjectType),
		Tags:                   types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(30 * time.Minute),
			Read:   timetypes.NewGoDurationValue(30 * time.Minute),
			Update: timetypes.NewGoDurationValue(30 * time.Minute),
			Delete: timetypes.NewGoDurationValue(30 * time.Minute),
		},
	}

	// Case 1: Simultaneous change (both CPU count and Cores per socket change)
	planModelSimultaneous := stateModel
	planModelSimultaneous.CpuCount = types.Int32Value(4)
	planModelSimultaneous.CoresPerSocket = types.Int32Value(2)

	plan := tfsdk.Plan{Schema: schemaObj}
	_ = plan.Set(ctx, &planModelSimultaneous)
	state := tfsdk.State{Schema: schemaObj}
	_ = state.Set(ctx, &stateModel)

	req := resource.UpdateRequest{
		Plan:  plan,
		State: state,
	}
	resp := &resource.UpdateResponse{
		State: tfsdk.State{Schema: schemaObj},
	}

	r.Update(ctx, req, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.NotNil(t, capturedInput)
	require.Equal(t, float64(4), capturedInput["cpuCount"])
	require.Equal(t, float64(2), capturedInput["coresPerSocket"])

	// Case 2: Only Cores per socket changes
	capturedInput = nil
	planModelCoresOnly := stateModel
	planModelCoresOnly.CoresPerSocket = types.Int32Value(2)

	_ = plan.Set(ctx, &planModelCoresOnly)
	req = resource.UpdateRequest{
		Plan:  plan,
		State: state,
	}
	resp = &resource.UpdateResponse{
		State: tfsdk.State{Schema: schemaObj},
	}

	r.Update(ctx, req, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.NotNil(t, capturedInput)
	require.Nil(t, capturedInput["cpuCount"])
	require.Equal(t, float64(2), capturedInput["coresPerSocket"])
}

func TestVMUpdate_AddsOnlyTheAppendedNICs(t *testing.T) {
	var addInput map[string]interface{}
	var polledTasks []interface{}

	var vmJSON map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(vmGQLFixture), &vmJSON))
	vmJSON["localDiskList"] = map[string]interface{}{"edges": []interface{}{}}
	vmJSON["networkInterfaceList"] = []interface{}{
		map[string]interface{}{
			"id": "nic-1", "label": "eth0", "defaultGwIp": "10.0.0.1", "network": map[string]interface{}{"id": "net-1"},
			"ipv4Addresses": []interface{}{map[string]interface{}{"IP": "10.0.0.5"}}, "ipv6Addresses": []interface{}{},
		},
		map[string]interface{}{
			"id": "nic-2", "label": "eth1", "defaultGwIp": "", "network": map[string]interface{}{"id": "net-1"},
			"ipv4Addresses": []interface{}{map[string]interface{}{"IP": "10.0.0.6"}}, "ipv6Addresses": []interface{}{},
		},
	}
	vmJSON["ipAddressList"] = map[string]interface{}{"edges": []interface{}{
		map[string]interface{}{"node": map[string]interface{}{"id": "ip-1", "IP": "10.0.0.5", "network": map[string]interface{}{"id": "net-1"}}},
		map[string]interface{}{"node": map[string]interface{}{"id": "ip-2", "IP": "10.0.0.6", "network": map[string]interface{}{"id": "net-1"}}},
	}}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var data interface{}
		switch gqlReq.Operation {
		case "addNICs":
			addInput = gqlReq.Variables["input"].(map[string]interface{})
			data = map[string]interface{}{"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-add"}}
		case "get":
			data = map[string]interface{}{"data": vmJSON}
		default:
			polledTasks = append(polledTasks, gqlReq.Variables["id"])
			data = map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-add", "state": "SUCCESS"}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))
	defer server.Close()

	ctx := context.Background()
	r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schemaObj := schemaResp.Schema

	existing := nicModel{
		ID:                  types.StringValue("nic-1"),
		NetworkID:           types.StringValue("net-1"),
		DefaultGatewayIP:    types.StringValue("10.0.0.1"),
		Label:               types.StringValue("eth0"),
		IPv4:                types.ListValueMust(ipv4ObjectType, []attr.Value{types.ObjectValueMust(ipv4ObjectType.AttrTypes, map[string]attr.Value{"id": types.StringValue("ip-1"), "ip": types.StringValue("10.0.0.5")})}),
		IPv6:                types.SetValueMust(types.StringType, []attr.Value{}),
		AutoAssignIp:        types.BoolValue(true),
		UseAsDefaultGateway: types.BoolValue(true),
	}
	appended := nicModel{
		ID:                  types.StringUnknown(),
		NetworkID:           types.StringValue("net-1"),
		DefaultGatewayIP:    types.StringUnknown(),
		Label:               types.StringUnknown(),
		IPv4:                types.ListUnknown(ipv4ObjectType),
		IPv6:                types.SetUnknown(types.StringType),
		AutoAssignIp:        types.BoolValue(false),
		UseAsDefaultGateway: types.BoolValue(false),
	}
	stateNICs, diags := types.ListValueFrom(ctx, nicObjectType, []nicModel{existing})
	require.False(t, diags.HasError(), diags)
	planNICs, diags := types.ListValueFrom(ctx, nicObjectType, []nicModel{existing, appended})
	require.False(t, diags.HasError(), diags)

	stateModel := vmResourceModel{
		ID:             types.StringValue("vh-1"),
		CpuCount:       types.Int32Value(2),
		CoresPerSocket: types.Int32Value(1),
		MemorySizeGB:   types.Int32Value(4),
		NICS:           stateNICs,
		Disks:          types.ListNull(diskObjectType),
		Tags:           types.SetNull(types.StringType),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(time.Minute),
			Read:   timetypes.NewGoDurationValue(time.Minute),
			Update: timetypes.NewGoDurationValue(time.Minute),
			Delete: timetypes.NewGoDurationValue(time.Minute),
		},
	}
	planModel := stateModel
	planModel.NICS = planNICs

	plan := tfsdk.Plan{Schema: schemaObj}
	require.False(t, plan.Set(ctx, &planModel).HasError())
	state := tfsdk.State{Schema: schemaObj}
	require.False(t, state.Set(ctx, &stateModel).HasError())

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaObj}}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	require.Equal(t, "vh-1", addInput["virtualHost"])
	require.Equal(t, []interface{}{
		map[string]interface{}{"network": "net-1", "autoAssignIp": false, "useAsDefaultGateway": false},
	}, addInput["interfaceList"])
	require.Equal(t, []interface{}{"task-add"}, polledTasks)

	require.True(t, resp.State.Raw.IsFullyKnown(), "Terraform rejects an applied state that still has unknown values")
	var got vmResourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	var nics []nicModel
	require.False(t, got.NICS.ElementsAs(ctx, &nics, false).HasError())
	require.Len(t, nics, 2)
	require.Equal(t, "nic-1", nics[0].ID.ValueString())
	require.Equal(t, types.BoolValue(true), nics[0].AutoAssignIp)
	require.Equal(t, types.BoolValue(true), nics[0].UseAsDefaultGateway)
	require.Equal(t, "nic-2", nics[1].ID.ValueString())
	require.Equal(t, "eth1", nics[1].Label.ValueString())
	require.Equal(t, types.BoolValue(false), nics[1].AutoAssignIp, "the planned auto_assign_ip of the new NIC must be kept")
	require.Equal(t, types.BoolValue(false), nics[1].UseAsDefaultGateway, "the planned use_as_default_gateway of the new NIC must be kept")
}

func TestVMUpdate_ExtendsAndAppendsDisks(t *testing.T) {
	var mutations []string
	var tasks []string
	inputs := map[string]map[string]interface{}{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		if err := json.NewDecoder(r.Body).Decode(&gqlReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch gqlReq.Operation {
		case "extendDisks", "createDisks":
			mutations = append(mutations, gqlReq.Operation)
			inputs[gqlReq.Operation] = gqlReq.Variables["input"].(map[string]interface{})
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{
				"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-" + gqlReq.Operation},
			}})
		case "get":
			disk := func(id string, size int) map[string]interface{} {
				return map[string]interface{}{"node": map[string]interface{}{"id": id, "key": 1, "sizeGB": size}}
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{
				"data": map[string]interface{}{
					"id":                   "vm-123",
					"customer":             map[string]interface{}{"id": "cust-123"},
					"dataProtectionPolicy": map[string]interface{}{"id": "dpp-123"},
					"domain":               map[string]interface{}{"id": "dom-123"},
					"project":              map[string]interface{}{"id": "proj-123"},
					"template":             map[string]interface{}{"id": "temp-123"},
					"tier":                 map[string]interface{}{"id": "tier-123"},
					"localDiskList": map[string]interface{}{"edges": []interface{}{
						disk("disk-1", 60), disk("disk-2", 50), disk("disk-3", 40),
					}},
				},
			}})
		default:
			tasks = append(tasks, gqlReq.Variables["id"].(string))
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{
				"taskExecution": map[string]interface{}{"id": gqlReq.Variables["id"], "state": "SUCCESS"},
			}})
		}
	}))
	defer server.Close()

	r := &vmResource{client: client.New(server.URL, "dummy-token", false, false)}
	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	disks := func(disks ...diskModel) types.List {
		list, diags := types.ListValueFrom(ctx, diskObjectType, disks)
		require.False(t, diags.HasError(), diags)
		return list
	}
	stateModel := vmResourceModel{
		ID:   types.StringValue("vm-123"),
		NICS: types.ListNull(nicObjectType),
		Tags: types.SetNull(types.StringType),
		Disks: disks(
			diskModel{ID: types.StringValue("disk-1"), SizeGB: types.Int32Value(35), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
			diskModel{ID: types.StringValue("disk-2"), SizeGB: types.Int32Value(50), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
		),
		Timeouts: timeoutsModel{
			Create: timetypes.NewGoDurationValue(30 * time.Minute),
			Read:   timetypes.NewGoDurationValue(30 * time.Minute),
			Update: timetypes.NewGoDurationValue(30 * time.Minute),
			Delete: timetypes.NewGoDurationValue(30 * time.Minute),
		},
	}
	planModel := stateModel
	planModel.Disks = disks(
		diskModel{ID: types.StringValue("disk-1"), SizeGB: types.Int32Value(60), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
		diskModel{ID: types.StringValue("disk-2"), SizeGB: types.Int32Value(50), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
		diskModel{ID: types.StringUnknown(), SizeGB: types.Int32Value(40), AllocationUnitSize: types.Int32Value(8192), WinDiskLetter: types.StringValue("E")},
	)

	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	require.False(t, plan.Set(ctx, &planModel).HasError())
	state := tfsdk.State{Schema: schemaResp.Schema}
	require.False(t, state.Set(ctx, &stateModel).HasError())
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}

	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, []string{"extendDisks", "createDisks"}, mutations)
	require.Equal(t, []string{"task-extendDisks", "task-createDisks"}, tasks)
	require.Equal(t, map[string]interface{}{
		"localDiskList": []interface{}{map[string]interface{}{"localDisk": "disk-1", "sizeGB": float64(60)}},
	}, inputs["extendDisks"])
	require.Equal(t, map[string]interface{}{
		"virtualHost": "vm-123",
		"localDiskList": []interface{}{
			map[string]interface{}{"sizeGB": float64(40), "allocationUnitSize": float64(8192), "winDiskLetter": "E"},
		},
	}, inputs["createDisks"])

	var got vmResourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	var gotDisks []diskModel
	require.False(t, got.Disks.ElementsAs(ctx, &gotDisks, false).HasError())
	require.Equal(t, []diskModel{
		{ID: types.StringValue("disk-1"), SizeGB: types.Int32Value(60), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
		{ID: types.StringValue("disk-2"), SizeGB: types.Int32Value(50), AllocationUnitSize: types.Int32Value(16384), WinDiskLetter: types.StringNull()},
		{ID: types.StringValue("disk-3"), SizeGB: types.Int32Value(40), AllocationUnitSize: types.Int32Value(8192), WinDiskLetter: types.StringValue("E")},
	}, gotDisks)
}
