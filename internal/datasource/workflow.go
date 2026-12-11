// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"
	"encoding/json"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &workflowDataSource{}
var _ datasource.DataSourceWithConfigValidators = &workflowDataSource{}

func NewWorkflowDataSource() datasource.DataSource { return &workflowDataSource{} }

type workflowDataSource struct{ client *client.OCPClient }

func (d *workflowDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workflow"
}
func (d *workflowDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *workflowDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}
func (d *workflowDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A workflow OCP can run on a virtual host, for example during provisioning or decommissioning." +
			" Look one up by `id` or `name`. If several workflows share a name, narrow it down with `customer_id`.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Optional: true, Computed: true},
			"name":        schema.StringAttribute{Optional: true, Computed: true},
			"customer_id": schema.StringAttribute{Optional: true, Computed: true},

			"region":                    schema.StringAttribute{Computed: true},
			"note":                      schema.StringAttribute{Computed: true},
			"os_family":                 schema.StringAttribute{Computed: true},
			"managed":                   schema.StringAttribute{Computed: true, Description: "`MANAGED`, `UNMANAGED` or `NONE`."},
			"default_order":             schema.Int32Attribute{Computed: true},
			"is_enabled":                schema.BoolAttribute{Computed: true},
			"is_executable_once":        schema.BoolAttribute{Computed: true},
			"is_provisioning_only":      schema.BoolAttribute{Computed: true},
			"is_provisioning_mandatory": schema.BoolAttribute{Computed: true},
			"is_decommission_only":      schema.BoolAttribute{Computed: true},
			"is_decommission_mandatory": schema.BoolAttribute{Computed: true},
			"default_can_fail":          schema.BoolAttribute{Computed: true},
			"params_json": schema.StringAttribute{
				Computed:    true,
				Description: "The JSON schema OCP validates the parameters of this workflow against, as compact JSON.",
			},
		},
	}
}

type workflowDataSourceModel struct {
	ID                      types.String `tfsdk:"id"`
	Name                    types.String `tfsdk:"name"`
	CustomerID              types.String `tfsdk:"customer_id"`
	Region                  types.String `tfsdk:"region"`
	Note                    types.String `tfsdk:"note"`
	OSFamily                types.String `tfsdk:"os_family"`
	Managed                 types.String `tfsdk:"managed"`
	DefaultOrder            types.Int32  `tfsdk:"default_order"`
	IsEnabled               types.Bool   `tfsdk:"is_enabled"`
	IsExecutableOnce        types.Bool   `tfsdk:"is_executable_once"`
	IsProvisioningOnly      types.Bool   `tfsdk:"is_provisioning_only"`
	IsProvisioningMandatory types.Bool   `tfsdk:"is_provisioning_mandatory"`
	IsDecommissionOnly      types.Bool   `tfsdk:"is_decommission_only"`
	IsDecommissionMandatory types.Bool   `tfsdk:"is_decommission_mandatory"`
	DefaultCanFail          types.Bool   `tfsdk:"default_can_fail"`
	ParamsJSON              types.String `tfsdk:"params_json"`
}

const workflowQuery = `
query get($id: GlobalID, $filters: WorkflowFilter, $required: Boolean! = true) {
  data: workflow(id: $id, filters: $filters, required: $required) {
    id
    name
    note
    region
    osFamily
    managed
    defaultOrder
    isEnabled
    isExecutableOnce
    isProvisioningOnly
    isProvisioningMandatory
    isDecommissionOnly
    isDecommissionMandatory
    defaultCanFail
    params
    customer { id }
  }
}
`

func (d *workflowDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data workflowDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	variables := map[string]interface{}{}
	if utils.IsKnown(data.ID) {
		variables["id"] = data.ID.ValueString()
	}
	filters := map[string]interface{}{}
	if utils.IsKnown(data.Name) {
		filters["name"] = map[string]string{"exact": data.Name.ValueString()}
	}
	if utils.IsKnown(data.CustomerID) {
		filters["customer"] = map[string]interface{}{"id": map[string]string{"exact": data.CustomerID.ValueString()}}
	}
	if len(filters) > 0 {
		variables["filters"] = filters
	}

	var result struct {
		Data struct {
			client.NodeGQL
			Name                    string
			Note                    *string
			Region                  *string
			OSFamily                *string `json:"osFamily"`
			Managed                 *string
			DefaultOrder            *int32 `json:"defaultOrder"`
			IsEnabled               *bool  `json:"isEnabled"`
			IsExecutableOnce        *bool  `json:"isExecutableOnce"`
			IsProvisioningOnly      *bool  `json:"isProvisioningOnly"`
			IsProvisioningMandatory *bool  `json:"isProvisioningMandatory"`
			IsDecommissionOnly      *bool  `json:"isDecommissionOnly"`
			IsDecommissionMandatory *bool  `json:"isDecommissionMandatory"`
			DefaultCanFail          *bool  `json:"defaultCanFail"`
			Params                  json.RawMessage
			Customer                *client.NodeGQL
		}
	}
	if err := d.client.Do(
		ctx,
		client.GQLRequest{Query: workflowQuery, Variables: variables, Operation: "get"},
		&result,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	w := result.Data
	data.ID = types.StringValue(w.ID)
	data.Name = types.StringValue(w.Name)
	data.CustomerID = types.StringNull()
	if w.Customer != nil {
		data.CustomerID = types.StringValue(w.Customer.ID)
	}
	data.Region = types.StringPointerValue(w.Region)
	data.Note = types.StringPointerValue(w.Note)
	data.OSFamily = types.StringPointerValue(w.OSFamily)
	data.Managed = types.StringPointerValue(w.Managed)
	data.DefaultOrder = types.Int32PointerValue(w.DefaultOrder)
	data.IsEnabled = types.BoolPointerValue(w.IsEnabled)
	data.IsExecutableOnce = types.BoolPointerValue(w.IsExecutableOnce)
	data.IsProvisioningOnly = types.BoolPointerValue(w.IsProvisioningOnly)
	data.IsProvisioningMandatory = types.BoolPointerValue(w.IsProvisioningMandatory)
	data.IsDecommissionOnly = types.BoolPointerValue(w.IsDecommissionOnly)
	data.IsDecommissionMandatory = types.BoolPointerValue(w.IsDecommissionMandatory)
	data.DefaultCanFail = types.BoolPointerValue(w.DefaultCanFail)
	params, err := utils.CompactJSON(w.Params)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", "invalid params returned by OCP: "+err.Error())
		return
	}
	data.ParamsJSON = params

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
