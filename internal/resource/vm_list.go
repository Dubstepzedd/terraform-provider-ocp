// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"fmt"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ list.ListResourceWithConfigure = &vmListResource{}
var _ list.ListResourceWithValidateConfig = &vmListResource{}

const vmListQuery = `
query list($filters: VirtualHostFilter, $after: String) {
  data: virtualHostList(filters: $filters, first: 100, after: $after) {
    pageInfo { hasNextPage endCursor }
    edges { node { id fullname } }
  }
}
`

func NewVMListResource() list.ListResource { return &vmListResource{} }

type vmListResource struct{ client *client.OCPClient }

type vmListModel struct {
	ProjectID  types.String `tfsdk:"project_id"`
	CustomerID types.String `tfsdk:"customer_id"`
	DomainID   types.String `tfsdk:"domain_id"`
}

func (m vmListModel) filters() map[string]interface{} {
	filters := map[string]interface{}{}
	for key, value := range map[string]types.String{"project": m.ProjectID, "customer": m.CustomerID, "domain": m.DomainID} {
		if utils.IsKnown(value) {
			filters[key] = map[string]interface{}{"id": map[string]interface{}{"exact": value.ValueString()}}
		}
	}
	return filters
}

func (m vmListModel) hasUnknown() bool {
	return m.ProjectID.IsUnknown() || m.CustomerID.IsUnknown() || m.DomainID.IsUnknown()
}

func addMissingVMListFilterError(diags *diag.Diagnostics) {
	diags.AddError(
		"Missing filter",
		"At least one of `project_id`, `customer_id` or `domain_id` must be set, to avoid listing every VM visible to the token.",
	)
}

func (r *vmListResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}

func (r *vmListResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*client.OCPClient)
}

func (r *vmListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the VMs matching the filters. At least one filter must be set.",
		Attributes: map[string]schema.Attribute{
			"project_id":  schema.StringAttribute{Optional: true, Description: "Only list VMs in this project."},
			"customer_id": schema.StringAttribute{Optional: true, Description: "Only list VMs of this customer."},
			"domain_id":   schema.StringAttribute{Optional: true, Description: "Only list VMs in this domain."},
		},
	}
}

func (r *vmListResource) ValidateListResourceConfig(ctx context.Context, req list.ValidateConfigRequest, resp *list.ValidateConfigResponse) {
	var cfg vmListModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() || cfg.hasUnknown() {
		return
	}
	if len(cfg.filters()) == 0 {
		addMissingVMListFilterError(&resp.Diagnostics)
	}
}

type vmListPage struct {
	PageInfo struct {
		HasNextPage bool
		EndCursor   string
	}
	Edges []struct {
		Node struct{ ID, Fullname string }
	}
}

func (r *vmListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var cfg vmListModel
	var diags diag.Diagnostics
	diags.Append(req.Config.Get(ctx, &cfg)...)
	filters := cfg.filters()
	if !diags.HasError() && len(filters) == 0 {
		addMissingVMListFilterError(&diags)
	}
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	stream.Results = func(push func(list.ListResult) bool) {
		var emitted int64
		after := ""
		for {
			variables := map[string]interface{}{"filters": filters}
			if after != "" {
				variables["after"] = after
			}
			var res struct{ Data vmListPage }
			if err := r.client.Do(ctx, client.GQLRequest{Query: vmListQuery, Variables: variables, Operation: "list"}, &res); err != nil {
				push(listError(ctx, req, "Client Error", err.Error()))
				return
			}

			for _, edge := range res.Data.Edges {
				result := r.newResult(ctx, req, edge.Node.ID, edge.Node.Fullname)
				if !push(result) || result.Diagnostics.HasError() {
					return
				}
				emitted++
				if req.Limit > 0 && emitted >= req.Limit {
					return
				}
			}

			if !res.Data.PageInfo.HasNextPage {
				return
			}
			if res.Data.PageInfo.EndCursor == "" {
				push(listError(ctx, req, "Client Error", fmt.Sprintf(
					"OCP reported more VMs after %d results but returned no cursor to continue from.", emitted)))
				return
			}
			after = res.Data.PageInfo.EndCursor
		}
	}
}

func listError(ctx context.Context, req list.ListRequest, summary string, detail string) list.ListResult {
	result := req.NewListResult(ctx)
	result.Diagnostics.AddError(summary, detail)
	return result
}

func (r *vmListResource) newResult(ctx context.Context, req list.ListRequest, id string, fullname string) list.ListResult {
	result := req.NewListResult(ctx)
	result.DisplayName = fullname
	result.Diagnostics.Append(setVMIdentity(ctx, result.Identity, fullname)...)
	if !req.IncludeResource || result.Diagnostics.HasError() {
		return result
	}

	var res struct{ Data client.VMGQL }
	if err := r.client.Do(
		ctx,
		client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"id": id}, Operation: "get"},
		&res,
	); err != nil {
		result.Diagnostics.AddError("Client Error", fmt.Sprintf("Could not read VM %q: %s", fullname, err))
		return result
	}

	model := vmResourceModel{
		NICS:              types.ListNull(nicObjectType),
		Disks:             types.ListNull(diskObjectType),
		JoinToDomain:      types.BoolValue(defaultJoinToDomain),
		AwaitDeletionTask: types.BoolValue(defaultAwaitDeletionTask),
		AllowRestart:      types.BoolValue(defaultAllowRestart),
	}
	result.Diagnostics.Append(defaultTimeoutsValue(defaultCreateTimeout, defaultReadTimeout, defaultUpdateTimeout, defaultDeleteTimeout).
		As(ctx, &model.Timeouts, basetypes.ObjectAsOptions{})...)
	result.Diagnostics.Append(model.intoModel(ctx, &res.Data)...)
	if result.Diagnostics.HasError() {
		return result
	}
	result.Diagnostics.Append(result.Resource.Set(ctx, &model)...)
	return result
}
