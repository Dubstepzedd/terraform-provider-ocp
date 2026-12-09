// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &projectDataSource{}

func NewProjectDataSource() datasource.DataSource { return &projectDataSource{} }

type projectDataSource struct{ client *client.OCPClient }

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}
func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up an existing project by `id` or `name`." +
			" Set `customer_id` as well when the same name may exist for more than one customer.",
		Attributes: map[string]schema.Attribute{
			"id":                schema.StringAttribute{Optional: true, Computed: true},
			"name":              schema.StringAttribute{Optional: true, Computed: true},
			"customer_id":       schema.StringAttribute{Optional: true, Computed: true},
			"separation_pod_id": schema.StringAttribute{Computed: true},
			"note":              schema.StringAttribute{Computed: true},
			"network_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "IDs of the networks allowed by the project's separation pod.",
			},
			"domain_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "IDs of the domains allowed by the project's separation pod.",
			},
			"tier_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "IDs of the tiers allowed by the project's separation pod.",
			},
		},
	}
}

type projectDataSourceModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	CustomerID      types.String `tfsdk:"customer_id"`
	SeparationPodID types.String `tfsdk:"separation_pod_id"`
	Note            types.String `tfsdk:"note"`
	NetworkIDs      types.Set    `tfsdk:"network_ids"`
	DomainIDs       types.Set    `tfsdk:"domain_ids"`
	TierIDs         types.Set    `tfsdk:"tier_ids"`
}

const projectDataSourceQuery = `
query get($id: GlobalID, $filters: ProjectFilter, $required: Boolean! = true) {
  data: project(id: $id, filters: $filters, required: $required) {
    id
    name
    note
    customer { id }
    separationPod {
      id
      networkList(first: 100) { totalCount edges { node { id } } }
      domainList(first: 100) { totalCount edges { node { id } } }
      tierList(first: 100) { totalCount edges { node { id } } }
    }
  }
}
`

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data projectDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !utils.IsKnown(data.ID) && !utils.IsKnown(data.Name) {
		resp.Diagnostics.AddError("Missing project identifier", "Set `id` or `name` to look up a project.")
		return
	}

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

	var res struct {
		Data struct {
			client.NodeGQL
			Name          string
			Note          string
			Customer      client.NodeGQL
			SeparationPod struct {
				ID       string
				Networks client.ConnectionNodeGQL `json:"networkList"`
				Domains  client.ConnectionNodeGQL `json:"domainList"`
				Tiers    client.ConnectionNodeGQL `json:"tierList"`
			}
		}
	}
	if err := d.client.Do(
		ctx,
		client.GQLRequest{Query: projectDataSourceQuery, Variables: map[string]interface{}{"filters": filters}, Operation: "get"},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	data.ID = types.StringValue(res.Data.ID)
	data.Name = types.StringValue(res.Data.Name)
	data.CustomerID = types.StringValue(res.Data.Customer.ID)
	data.SeparationPodID = types.StringValue(res.Data.SeparationPod.ID)
	data.Note = types.StringValue(res.Data.Note)
	data.NetworkIDs = utils.GetTFSetFromGQLConnection(ctx, res.Data.SeparationPod.Networks, &resp.Diagnostics)
	data.DomainIDs = utils.GetTFSetFromGQLConnection(ctx, res.Data.SeparationPod.Domains, &resp.Diagnostics)
	data.TierIDs = utils.GetTFSetFromGQLConnection(ctx, res.Data.SeparationPod.Tiers, &resp.Diagnostics)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
