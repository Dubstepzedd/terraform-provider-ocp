// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These mirror the schema Defaults below. defaultAutoAssignIP is also reused
// when reconstructing a NIC that has no matching prior state entry (e.g. on
// import), since it has no API equivalent to read back - it only describes how
// the NIC was configured at creation time (auto-assigning an IP).
const (
	defaultAutoAssignIP        = true
	defaultUseAsDefaultGateway = false
)

func nicsAttribute() schema.ListNestedAttribute {
	// TODO: Make this into Map with Label key?
	return schema.ListNestedAttribute{
		Optional: true,
		Computed: true,
		Default:  listdefault.StaticValue(types.ListValueMust(nicObjectType, []attr.Value{})),
		Description: "NICs can be added to an existing VM in place by appending them to the end of the list." +
			" Any other change to the list (removing, reordering or changing an existing NIC) recreates the VM.",
		PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplaceIf(
			replaceUnlessNICsAppended,
			"Terraform will destroy and recreate the resource unless NICs are only appended to the end of the list.",
			"Terraform will destroy and recreate the resource unless NICs are only appended to the end of the list.",
		)},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					Computed:      true,
					PlanModifiers: []planmodifier.String{useStateForUnknownUnlessNull{}},
				},
				"network_id": schema.StringAttribute{
					Required: true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
						replaceStringUnlessNICAppended,
						"Terraform will destroy and recreate the resource if the network of an existing NIC changes.",
						"Terraform will destroy and recreate the resource if the network of an existing NIC changes.",
					)},
				},
				"label": schema.StringAttribute{
					Computed:      true,
					PlanModifiers: []planmodifier.String{useStateForUnknownUnlessNull{}},
				},
				"default_gateway_ip": schema.StringAttribute{
					Computed:      true,
					PlanModifiers: []planmodifier.String{useStateForUnknownUnlessNull{}},
				},
				"ipv4": schema.ListNestedAttribute{
					Optional: true,
					Computed: true,
					PlanModifiers: []planmodifier.List{
						listplanmodifier.RequiresReplaceIf(
							replaceListUnlessNICAppended,
							"Terraform will destroy and recreate the resource if the IPv4 addresses of an existing NIC change.",
							"Terraform will destroy and recreate the resource if the IPv4 addresses of an existing NIC change.",
						),
						useStateForUnknownUnlessNull{},
					},
					NestedObject: schema.NestedAttributeObject{
						Attributes: map[string]schema.Attribute{
							"id": schema.StringAttribute{
								Computed:      true,
								PlanModifiers: []planmodifier.String{useStateForUnknownUnlessNull{}},
							},
							"ip": schema.StringAttribute{
								Computed: true,
								Optional: true,
							},
						},
					},
				},
				"ipv6": schema.SetAttribute{
					ElementType: types.StringType,
					Computed:    true,
					PlanModifiers: []planmodifier.Set{
						setplanmodifier.RequiresReplaceIf(
							replaceSetUnlessNICAppended,
							"Terraform will destroy and recreate the resource if the IPv6 addresses of an existing NIC change.",
							"Terraform will destroy and recreate the resource if the IPv6 addresses of an existing NIC change.",
						),
						useStateForUnknownUnlessNull{},
					},
				},
				"auto_assign_ip": schema.BoolAttribute{
					Description: "Only used when the VM is created: assign a free IP automatically instead of using `ipv4`." +
						" Not readable via the OCP API; seeded to its default on import. Changing it later does not recreate the VM.",
					Optional:      true,
					Computed:      true,
					Default:       booldefault.StaticBool(defaultAutoAssignIP),
					PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				},
				"use_as_default_gateway": schema.BoolAttribute{
					Description: "Only used when the VM is created: use this NIC as the VM's default gateway." +
						" On import it is derived from whether the NIC reports a gateway IP (`default_gateway_ip`). Changing it later does not recreate the VM.",
					Optional:      true,
					Computed:      true,
					Default:       booldefault.StaticBool(defaultUseAsDefaultGateway),
					PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				},
			},
		},
	}
}

func replaceUnlessNICsAppended(_ context.Context, req planmodifier.ListRequest, resp *listplanmodifier.RequiresReplaceIfFuncResponse) {
	planned, current := len(req.PlanValue.Elements()), len(req.StateValue.Elements())
	resp.RequiresReplace = req.PlanValue.IsUnknown() || current == 0 || planned < current
}

type useStateForUnknownUnlessNull struct{}

func (useStateForUnknownUnlessNull) Description(_ context.Context) string {
	return "Once set, the value of this attribute in state will not change."
}

func (useStateForUnknownUnlessNull) MarkdownDescription(_ context.Context) string {
	return "Once set, the value of this attribute in state will not change."
}

func (useStateForUnknownUnlessNull) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (useStateForUnknownUnlessNull) PlanModifyList(_ context.Context, req planmodifier.ListRequest, resp *planmodifier.ListResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.StateValue
}

func (useStateForUnknownUnlessNull) PlanModifySet(_ context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.StateValue
}

func nicAppended(ctx context.Context, state tfsdk.State, nicAttribute path.Path) bool {
	var networkID types.String
	diags := state.GetAttribute(ctx, nicAttribute.ParentPath().AtName("network_id"), &networkID)
	return !diags.HasError() && networkID.IsNull()
}

func replaceStringUnlessNICAppended(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !nicAppended(ctx, req.State, req.Path)
}

func replaceListUnlessNICAppended(ctx context.Context, req planmodifier.ListRequest, resp *listplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !nicAppended(ctx, req.State, req.Path)
}

func replaceSetUnlessNICAppended(ctx context.Context, req planmodifier.SetRequest, resp *setplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !nicAppended(ctx, req.State, req.Path)
}

var ipv4ObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"id": types.StringType,
		"ip": types.StringType,
	},
}

var nicObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"id":                     types.StringType,
		"network_id":             types.StringType,
		"default_gateway_ip":     types.StringType,
		"label":                  types.StringType,
		"ipv4":                   types.ListType{ElemType: ipv4ObjectType},
		"ipv6":                   types.SetType{ElemType: types.StringType},
		"auto_assign_ip":         types.BoolType,
		"use_as_default_gateway": types.BoolType,
	},
}

type ipv4Model struct {
	ID types.String `tfsdk:"id"`
	IP types.String `tfsdk:"ip"`
}

type nicModel struct {
	ID                  types.String `tfsdk:"id"`
	NetworkID           types.String `tfsdk:"network_id"`
	DefaultGatewayIP    types.String `tfsdk:"default_gateway_ip"`
	Label               types.String `tfsdk:"label"`
	IPv4                types.List   `tfsdk:"ipv4"`
	IPv6                types.Set    `tfsdk:"ipv6"`
	AutoAssignIp        types.Bool   `tfsdk:"auto_assign_ip"`
	UseAsDefaultGateway types.Bool   `tfsdk:"use_as_default_gateway"`
}

func (nic *nicModel) intoModel(ctx context.Context, data *client.NICGQL, data_ips []*client.VMIPGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	nic.ID = types.StringValue(data.ID)
	nic.NetworkID = types.StringValue(data.Network.ID)
	nic.Label = types.StringValue(data.Label)
	nic.DefaultGatewayIP = types.StringValue(data.DefaultGatewayIP)

	ipv4 := make([]ipv4Model, 0, len(data.IPv4Addresses))
	for _, ip := range data.IPv4Addresses {
		tfIP := ipv4Model{IP: types.StringValue(ip.IP)}
		for _, vm_ip_obj := range data_ips {
			if vm_ip_obj.IP == ip.IP && data.Network.ID == vm_ip_obj.Network.ID {
				tfIP.ID = types.StringValue(vm_ip_obj.ID)
				break
			}
		}
		ipv4 = append(ipv4, tfIP)
	}

	tfList, diags := types.ListValueFrom(ctx, ipv4ObjectType, ipv4)
	nic.IPv4 = tfList

	gqlIPv6 := make([]string, 0, len(data.IPv6Addresses))
	for _, ip := range data.IPv6Addresses {
		gqlIPv6 = append(gqlIPv6, ip.IP)
	}
	ipv6, diag := types.SetValueFrom(ctx, types.StringType, gqlIPv6)
	diags.Append(diag...)
	nic.IPv6 = ipv6

	return diags
}

func (vm *vmResourceModel) fromNICsGQL(ctx context.Context, data []client.NICGQL, data_ips []*client.VMIPGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	current_nics := make([]nicModel, 0, len(vm.NICS.Elements()))
	diags.Append(vm.NICS.ElementsAs(ctx, &current_nics, false)...)
	if diags.HasError() {
		return diags
	}

	nics := make([]nicModel, 0, len(data))
	used := make([]bool, len(current_nics))
	// TODO: this does not respect the orders now!
	for _, nicGQL := range data {
		var nic *nicModel
		// Attempting to match to current state, so that _wo arguments are preserved
		for i := range current_nics {
			if !used[i] && nicGQL.ID == current_nics[i].ID.ValueString() {
				used[i], nic = true, &current_nics[i]
				break
			}
		}
		if nic == nil {
			for i := range current_nics {
				if !used[i] && current_nics[i].NetworkID.ValueString() == nicGQL.Network.ID {
					used[i], nic = true, &current_nics[i]
					break
				}
			}
		}
		if nic == nil {
			// No prior state to preserve _wo arguments from (e.g. this is an
			// import). auto_assign_ip is not readable from the API, so fall back
			// to the schema default rather than leaving it null - that keeps a
			// plan matching the common/default config a no-op. use_as_default_gateway
			// is derived from the NIC's gateway IP, which the API reports only on the
			// NIC that carries the default gateway.
			nic = &nicModel{
				AutoAssignIp:        types.BoolValue(defaultAutoAssignIP),
				UseAsDefaultGateway: types.BoolValue(nicGQL.DefaultGatewayIP != ""),
			}
		}
		diags.Append(nic.intoModel(ctx, &nicGQL, data_ips)...)
		nics = append(nics, *nic)
	}
	nicsList, diag := types.ListValueFrom(ctx, nicObjectType, nics)
	diags.Append(diag...)
	vm.NICS = nicsList
	return diags
}
