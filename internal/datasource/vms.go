// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &vmsDataSource{}
var _ datasource.DataSourceWithConfigValidators = &vmsDataSource{}

func NewVMsDataSource() datasource.DataSource { return &vmsDataSource{} }

type vmsDataSource struct{ client *client.OCPClient }

func (d *vmsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vms"
}
func (d *vmsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *vmsDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(path.MatchRoot("project_id"), path.MatchRoot("customer_id"), path.MatchRoot("domain_id")),
	}
}
func (d *vmsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The virtual machines matching a project, customer or domain. At least one of `project_id`," +
			" `customer_id` and `domain_id` is required. When several are set, only virtual machines matching all of them are returned.",
		Attributes: map[string]schema.Attribute{
			"project_id":  schema.StringAttribute{Optional: true},
			"customer_id": schema.StringAttribute{Optional: true},
			"domain_id":   schema.StringAttribute{Optional: true},

			"vms": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":       schema.StringAttribute{Computed: true},
						"hostname": schema.StringAttribute{Computed: true},
						"fullname": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

type vmsDataSourceModel struct {
	ProjectID  types.String        `tfsdk:"project_id"`
	CustomerID types.String        `tfsdk:"customer_id"`
	DomainID   types.String        `tfsdk:"domain_id"`
	VMs        []vmsDataSourceItem `tfsdk:"vms"`
}

type vmsDataSourceItem struct {
	ID       types.String `tfsdk:"id"`
	Hostname types.String `tfsdk:"hostname"`
	Fullname types.String `tfsdk:"fullname"`
}

const vmsQuery = `
query list($filters: VirtualHostFilter, $after: String) {
  data: virtualHostList(filters: $filters, first: 100, after: $after) {
    pageInfo { hasNextPage endCursor }
    edges { node { id hostname fullname } }
  }
}
`

func (d *vmsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data vmsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filters := vmFilters(data.ProjectID, data.CustomerID, data.DomainID)
	data.VMs = []vmsDataSourceItem{}
	var after *string
	for {
		variables := map[string]interface{}{"filters": filters}
		if after != nil {
			variables["after"] = *after
		}

		var result struct {
			Data struct {
				PageInfo struct {
					HasNextPage bool    `json:"hasNextPage"`
					EndCursor   *string `json:"endCursor"`
				} `json:"pageInfo"`
				Edges []struct {
					Node struct {
						client.NodeGQL
						Hostname string
						Fullname string
					}
				}
			}
		}
		if err := d.client.Do(
			ctx,
			client.GQLRequest{Query: vmsQuery, Variables: variables, Operation: "list"},
			&result,
			&client.DoOpts{Diags: &resp.Diagnostics},
		); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
			return
		}

		for _, e := range result.Data.Edges {
			data.VMs = append(data.VMs, vmsDataSourceItem{
				ID:       types.StringValue(e.Node.ID),
				Hostname: types.StringValue(e.Node.Hostname),
				Fullname: types.StringValue(e.Node.Fullname),
			})
		}

		if !result.Data.PageInfo.HasNextPage {
			break
		}
		if result.Data.PageInfo.EndCursor == nil || *result.Data.PageInfo.EndCursor == "" {
			resp.Diagnostics.AddError("Client Error", "OCP reported another page of virtual machines but returned no cursor to read it with")
			return
		}
		if after != nil && *after == *result.Data.PageInfo.EndCursor {
			resp.Diagnostics.AddError("Client Error", "OCP returned the same cursor for two pages of virtual machines")
			return
		}
		after = result.Data.PageInfo.EndCursor
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
