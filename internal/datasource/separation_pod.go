// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &separationPodDataSource{}
var _ datasource.DataSourceWithConfigValidators = &separationPodDataSource{}

func NewSeparationPodDataSource() datasource.DataSource { return &separationPodDataSource{} }

type separationPodDataSource struct{ client *client.OCPClient }

func (d *separationPodDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_separation_pod"
}
func (d *separationPodDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *separationPodDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}
func (d *separationPodDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Container for separating customer resources used by projects." +
			"\nLook one up by `id` or `name`. If several separation pods share a name, narrow it down with `customer_id`.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Optional: true, Computed: true, Description: "The ID of the separation pod."},
			"name":        schema.StringAttribute{Optional: true, Computed: true},
			"customer_id": schema.StringAttribute{Optional: true, Computed: true},

			"note":     schema.StringAttribute{Computed: true},
			"solution": schema.StringAttribute{Computed: true, Description: "`OCP`, `TDL`, `CAAS` or `AZURE`."},

			"allow_shared_primary_cluster":   schema.BoolAttribute{Computed: true},
			"allow_shared_secondary_cluster": schema.BoolAttribute{Computed: true},

			"os_distributions":           schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"data_protection_policy_ids": schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"dedicated_cluster_ids":      schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"domain_ids":                 schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"network_ids":                schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"patching_window_ids":        schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"tier_ids":                   schema.SetAttribute{ElementType: types.StringType, Computed: true},
			"workflow_ids":               schema.SetAttribute{ElementType: types.StringType, Computed: true},

			"add_new_data_protection_policies": schema.BoolAttribute{Computed: true},
			"add_new_dedicated_clusters":       schema.BoolAttribute{Computed: true},
			"add_new_domains":                  schema.BoolAttribute{Computed: true},
			"add_new_networks":                 schema.BoolAttribute{Computed: true},
			"add_new_os_distributions":         schema.BoolAttribute{Computed: true},
			"add_new_patching_windows":         schema.BoolAttribute{Computed: true},
			"add_new_tiers":                    schema.BoolAttribute{Computed: true},
			"add_new_workflows":                schema.BoolAttribute{Computed: true},
		},
	}
}

type separationPodDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	CustomerID types.String `tfsdk:"customer_id"`
	Note       types.String `tfsdk:"note"`
	Solution   types.String `tfsdk:"solution"`

	AllowSharedPrimaryCluster   types.Bool `tfsdk:"allow_shared_primary_cluster"`
	AllowSharedSecondaryCluster types.Bool `tfsdk:"allow_shared_secondary_cluster"`

	AddNewDataProtectionPolicies types.Bool `tfsdk:"add_new_data_protection_policies"`
	AddNewDedicatedClusters      types.Bool `tfsdk:"add_new_dedicated_clusters"`
	AddNewDomains                types.Bool `tfsdk:"add_new_domains"`
	AddNewNetworks               types.Bool `tfsdk:"add_new_networks"`
	AddNewOsDistributions        types.Bool `tfsdk:"add_new_os_distributions"`
	AddNewPatchingWindows        types.Bool `tfsdk:"add_new_patching_windows"`
	AddNewWorkflows              types.Bool `tfsdk:"add_new_workflows"`
	AddNewTiers                  types.Bool `tfsdk:"add_new_tiers"`

	OSDistributions         types.Set `tfsdk:"os_distributions"`
	DataProtectionPolicyIDs types.Set `tfsdk:"data_protection_policy_ids"`
	DedicatedClusterIDs     types.Set `tfsdk:"dedicated_cluster_ids"`
	DomainIDs               types.Set `tfsdk:"domain_ids"`
	NetworkIDs              types.Set `tfsdk:"network_ids"`
	PatchingWindowIDs       types.Set `tfsdk:"patching_window_ids"`
	TierIDs                 types.Set `tfsdk:"tier_ids"`
	WorkflowIDs             types.Set `tfsdk:"workflow_ids"`
}

func (d *separationPodDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data separationPodDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	variables := map[string]interface{}{}
	filters := map[string]interface{}{}
	if utils.IsKnown(data.ID) {
		filters["id"] = map[string]string{"exact": data.ID.ValueString()}
	}
	if utils.IsKnown(data.Name) {
		filters["name"] = map[string]string{"exact": data.Name.ValueString()}
	}
	if utils.IsKnown(data.CustomerID) {
		filters["customer"] = map[string]interface{}{"id": map[string]string{"exact": data.CustomerID.ValueString()}}
	}
	if len(filters) > 0 {
		variables["filters"] = filters
	}

	var result struct{ Data client.SeparationPodGQL }
	if err := d.client.Do(
		ctx,
		client.GQLRequest{Query: client.SeparationPodQuery, Variables: variables, Operation: "get"},
		&result,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	p := result.Data
	data.ID = types.StringValue(p.ID)
	data.CustomerID = types.StringValue(p.Customer.ID)
	data.Name = types.StringValue(p.Name)
	data.Note = types.StringValue(p.Note)
	data.Solution = types.StringValue(p.Solution)

	data.AllowSharedPrimaryCluster = types.BoolValue(p.AllowSharedPrimaryCluster)
	data.AllowSharedSecondaryCluster = types.BoolValue(p.AllowSharedSecondaryCluster)

	data.AddNewDataProtectionPolicies = types.BoolValue(p.AddNewDataProtectionPolicies)
	data.AddNewDedicatedClusters = types.BoolValue(p.AddNewDedicatedClusters)
	data.AddNewDomains = types.BoolValue(p.AddNewDomains)
	data.AddNewNetworks = types.BoolValue(p.AddNewNetworks)
	data.AddNewTiers = types.BoolValue(p.AddNewTiers)
	data.AddNewOsDistributions = types.BoolValue(p.AddNewOsDistributions)
	data.AddNewPatchingWindows = types.BoolValue(p.AddNewPatchingWindows)
	data.AddNewWorkflows = types.BoolValue(p.AddNewWorkflows)

	osDistributions, diags := types.SetValueFrom(ctx, types.StringType, p.OSDistributions)
	resp.Diagnostics.Append(diags...)
	data.OSDistributions = osDistributions
	data.DataProtectionPolicyIDs = utils.GetTFSetFromGQLConnection(ctx, p.DataProtectionPolicies, &resp.Diagnostics)
	data.DedicatedClusterIDs = utils.GetTFSetFromGQLConnection(ctx, p.DedicatedClusters, &resp.Diagnostics)
	data.DomainIDs = utils.GetTFSetFromGQLConnection(ctx, p.Domains, &resp.Diagnostics)
	data.NetworkIDs = utils.GetTFSetFromGQLConnection(ctx, p.Networks, &resp.Diagnostics)
	data.PatchingWindowIDs = utils.GetTFSetFromGQLConnection(ctx, p.PatchingWindows, &resp.Diagnostics)
	data.TierIDs = utils.GetTFSetFromGQLConnection(ctx, p.Tiers, &resp.Diagnostics)
	data.WorkflowIDs = utils.GetTFSetFromGQLConnection(ctx, p.Workflows, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
