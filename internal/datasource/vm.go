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

var _ datasource.DataSourceWithConfigure = &vmDataSource{}
var _ datasource.DataSourceWithConfigValidators = &vmDataSource{}

func NewVMDataSource() datasource.DataSource { return &vmDataSource{} }

type vmDataSource struct{ client *client.OCPClient }

func (d *vmDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}
func (d *vmDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *vmDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.AtLeastOneOf(path.MatchRoot("id"), path.MatchRoot("hostname")),
	}
}
func (d *vmDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing virtual machine. Look it up by `id` or `hostname`." +
			" If several virtual machines share a hostname, narrow it down with `project_id`, `customer_id` or `domain_id`.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Optional: true, Computed: true, Description: "The ID of the virtual machine."},
			"hostname":    schema.StringAttribute{Optional: true, Computed: true},
			"project_id":  schema.StringAttribute{Optional: true, Computed: true},
			"customer_id": schema.StringAttribute{Optional: true, Computed: true},
			"domain_id":   schema.StringAttribute{Optional: true, Computed: true},

			"fullname":         schema.StringAttribute{Computed: true},
			"tier_id":          schema.StringAttribute{Computed: true},
			"template_id":      schema.StringAttribute{Computed: true},
			"region":           schema.StringAttribute{Computed: true},
			"cpu_count":        schema.Int32Attribute{Computed: true},
			"cores_per_socket": schema.Int32Attribute{Computed: true},
			"memory_size_gb":   schema.Int32Attribute{Computed: true},
			"note":             schema.StringAttribute{Computed: true},
			"state":            schema.StringAttribute{Computed: true},
			"power_state":      schema.StringAttribute{Computed: true},
		},
	}
}

type vmDataSourceModel struct {
	ID             types.String `tfsdk:"id"`
	Hostname       types.String `tfsdk:"hostname"`
	ProjectID      types.String `tfsdk:"project_id"`
	CustomerID     types.String `tfsdk:"customer_id"`
	DomainID       types.String `tfsdk:"domain_id"`
	Fullname       types.String `tfsdk:"fullname"`
	TierID         types.String `tfsdk:"tier_id"`
	TemplateID     types.String `tfsdk:"template_id"`
	Region         types.String `tfsdk:"region"`
	CPUCount       types.Int32  `tfsdk:"cpu_count"`
	CoresPerSocket types.Int32  `tfsdk:"cores_per_socket"`
	MemorySizeGB   types.Int32  `tfsdk:"memory_size_gb"`
	Note           types.String `tfsdk:"note"`
	State          types.String `tfsdk:"state"`
	PowerState     types.String `tfsdk:"power_state"`
}

const vmQuery = `
query get($id: GlobalID, $filters: VirtualHostFilter, $required: Boolean! = true) {
  data: virtualHost(id: $id, filters: $filters, required: $required) {
    id
    hostname
    fullname
    region
    cpuCount
    coresPerSocket
    memorySizeGB
    note
    state
    powerState
    tier { id }
    template { id }
    project { id }
    customer { id }
    domain { id }
  }
}
`

func vmFilters(projectID, customerID, domainID types.String) map[string]interface{} {
	filters := map[string]interface{}{"isDeleted": map[string]bool{"exact": false}}
	if utils.IsKnown(projectID) {
		filters["project"] = map[string]interface{}{"id": map[string]string{"exact": projectID.ValueString()}}
	}
	if utils.IsKnown(customerID) {
		filters["customer"] = map[string]interface{}{"id": map[string]string{"exact": customerID.ValueString()}}
	}
	if utils.IsKnown(domainID) {
		filters["domain"] = map[string]interface{}{"id": map[string]string{"exact": domainID.ValueString()}}
	}
	return filters
}

func (d *vmDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data vmDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	variables := map[string]interface{}{}
	filters := vmFilters(data.ProjectID, data.CustomerID, data.DomainID)
	if utils.IsKnown(data.ID) {
		filters["id"] = map[string]string{"exact": data.ID.ValueString()}
	}
	if utils.IsKnown(data.Hostname) {
		filters["hostname"] = map[string]string{"exact": data.Hostname.ValueString()}
	}
	if len(filters) > 0 {
		variables["filters"] = filters
	}

	var result struct {
		Data struct {
			client.NodeGQL
			Hostname       string
			Fullname       string
			Region         *string
			CPUCount       *int32 `json:"cpuCount"`
			CoresPerSocket *int32 `json:"coresPerSocket"`
			MemorySizeGB   *int32 `json:"memorySizeGB"`
			Note           *string
			State          *string
			PowerState     *string `json:"powerState"`
			Tier           *client.NodeGQL
			Template       *client.NodeGQL
			Project        *client.NodeGQL
			Customer       *client.NodeGQL
			Domain         *client.NodeGQL
		}
	}
	if err := d.client.Do(
		ctx,
		client.GQLRequest{Query: vmQuery, Variables: variables, Operation: "get"},
		&result,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	vm := result.Data
	data.ID = types.StringValue(vm.ID)
	data.Hostname = types.StringValue(vm.Hostname)
	data.Fullname = types.StringValue(vm.Fullname)
	data.ProjectID = nodeIDOrNull(vm.Project)
	data.CustomerID = nodeIDOrNull(vm.Customer)
	data.DomainID = nodeIDOrNull(vm.Domain)
	data.TierID = nodeIDOrNull(vm.Tier)
	data.TemplateID = nodeIDOrNull(vm.Template)
	data.Region = types.StringPointerValue(vm.Region)
	data.CPUCount = types.Int32PointerValue(vm.CPUCount)
	data.CoresPerSocket = types.Int32PointerValue(vm.CoresPerSocket)
	data.MemorySizeGB = types.Int32PointerValue(vm.MemorySizeGB)
	data.Note = types.StringPointerValue(vm.Note)
	data.State = types.StringPointerValue(vm.State)
	data.PowerState = types.StringPointerValue(vm.PowerState)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func nodeIDOrNull(n *client.NodeGQL) types.String {
	if n == nil {
		return types.StringNull()
	}
	return types.StringValue(n.ID)
}
