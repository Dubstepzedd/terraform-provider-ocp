// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.ResourceWithConfigure = &vmSnapshotResource{}
var _ resource.ResourceWithImportState = &vmSnapshotResource{}

func NewVMSnapshotResource() resource.Resource { return &vmSnapshotResource{} }

type vmSnapshotResource struct{ client *client.OCPClient }

func (r *vmSnapshotResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm_snapshot"
}
func (r *vmSnapshotResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*client.OCPClient)
}
func (r *vmSnapshotResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Consistent snapshot group of a virtual machine. Snapshots are removed by the system once their" +
			" retention passes, which removes this resource from the state on the next refresh.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "ID of the snapshot group.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"vm_id": schema.StringAttribute{
				Required:      true,
				Description:   "ID of the virtual machine (`ocp_vm`) to snapshot.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"note": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"retention": schema.Int32Attribute{
				Optional: true,
				Computed: true,
				Description: "Retention of the snapshots in days. Changing it updates every snapshot of the group in place." +
					" Limits are enforced by the API. When omitted, the API default is used and the value is derived" +
					" from the creation and expiry time of the snapshots.",
				PlanModifiers: []planmodifier.Int32{int32planmodifier.UseStateForUnknown()},
			},
			"replicate_to_backup": schema.BoolAttribute{
				Optional:      true,
				Description:   "Not readable via the OCP API. Kept as configured on refresh, null after import.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"replicate_to_archive": schema.BoolAttribute{
				Optional:      true,
				Description:   "Not readable via the OCP API. Kept as configured on refresh, null after import.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"retention_on_backup": schema.Int32Attribute{
				Optional:      true,
				Description:   "Retention in days on backup. Not readable via the OCP API. Kept as configured on refresh, null after import.",
				PlanModifiers: []planmodifier.Int32{int32planmodifier.RequiresReplace()},
			},
			"retention_on_archive": schema.Int32Attribute{
				Optional:      true,
				Description:   "Retention in days on archive. Not readable via the OCP API. Kept as configured on refresh, null after import.",
				PlanModifiers: []planmodifier.Int32{int32planmodifier.RequiresReplace()},
			},
			"is_immutable": schema.BoolAttribute{
				Optional: true,
				Description: "Immutable snapshots cannot be removed before they expire." +
					" Not readable via the OCP API. Kept as configured on refresh, null after import.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"snapshot_ids": schema.SetAttribute{
				Computed:      true,
				ElementType:   types.StringType,
				Description:   "IDs of the snapshots of the group.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"datastore_snapshot_id": schema.StringAttribute{
				Computed: true,
				Description: "ID of the snapshot of the virtual machine's datastore. Null when the group does not contain" +
					" exactly one.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"expires_at": schema.StringAttribute{
				Computed:    true,
				Description: "Earliest expiry time of the snapshots of the group.",
			},
			"timeouts": timeoutAttribute(ctx, "20m", "15s", "20m", "20m"),
		},
	}
}

type vmSnapshotResourceModel struct {
	ID                  types.String  `tfsdk:"id"`
	VMID                types.String  `tfsdk:"vm_id"`
	Note                types.String  `tfsdk:"note"`
	Retention           types.Int32   `tfsdk:"retention"`
	ReplicateToBackup   types.Bool    `tfsdk:"replicate_to_backup"`
	ReplicateToArchive  types.Bool    `tfsdk:"replicate_to_archive"`
	RetentionOnBackup   types.Int32   `tfsdk:"retention_on_backup"`
	RetentionOnArchive  types.Int32   `tfsdk:"retention_on_archive"`
	IsImmutable         types.Bool    `tfsdk:"is_immutable"`
	SnapshotIDs         types.Set     `tfsdk:"snapshot_ids"`
	DatastoreSnapshotID types.String  `tfsdk:"datastore_snapshot_id"`
	ExpiresAt           types.String  `tfsdk:"expires_at"`
	Timeouts            timeoutsModel `tfsdk:"timeouts"`
}

func parseSnapshotTime(value *string) (time.Time, bool) {
	if value == nil {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	return parsed, err == nil
}

func (s *vmSnapshotResourceModel) fromGQL(ctx context.Context, group *client.SnapshotGroupGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	snapshots := group.Snapshots.GetNodes()

	s.ID = types.StringValue(group.ID)
	if !utils.IsKnown(s.VMID) {
		if ids := group.VirtualHosts.GetIDs(); len(ids) == 1 {
			s.VMID = types.StringValue(ids[0])
		}
	}
	if !utils.IsKnown(s.Note) {
		s.Note = types.StringValue(snapshots[0].Note)
	}

	snapshotIDs := make([]string, 0, len(snapshots))
	var expiresAt *string
	var earliest time.Time
	retention := types.Int32Null()
	for _, snapshot := range snapshots {
		snapshotIDs = append(snapshotIDs, snapshot.ID)
		if expires, ok := parseSnapshotTime(snapshot.ExpiresAt); ok {
			if expiresAt == nil || expires.Before(earliest) {
				expiresAt, earliest = snapshot.ExpiresAt, expires
				retention = types.Int32Null()
				if created, ok := parseSnapshotTime(snapshot.CreatedAt); ok {
					retention = types.Int32Value(int32(math.Round(expires.Sub(created).Hours() / 24)))
				}
			}
		}
	}

	set, setDiags := types.SetValueFrom(ctx, types.StringType, snapshotIDs)
	diags.Append(setDiags...)
	s.SnapshotIDs = set
	s.ExpiresAt = types.StringPointerValue(expiresAt)
	if !utils.IsKnown(s.Retention) {
		s.Retention = retention
	}

	return diags
}

func (r *vmSnapshotResource) refresh(ctx context.Context, data *vmSnapshotResourceModel, diags *diag.Diagnostics) bool {
	group, err := r.client.GetSnapshotGroup(ctx, data.ID.ValueString(), &client.DoOpts{Diags: diags})
	if err != nil {
		diags.AddError("Client Error", err.Error())
		return true
	}
	if group == nil {
		return false
	}

	diags.Append(data.fromGQL(ctx, group)...)

	data.DatastoreSnapshotID = types.StringNull()
	if utils.IsKnown(data.VMID) {
		id, err := r.client.GetDatastoreSnapshotID(ctx, data.ID.ValueString(), data.VMID.ValueString(), &client.DoOpts{Diags: diags})
		switch {
		case err == nil:
			data.DatastoreSnapshotID = types.StringValue(id)
		case !errors.Is(err, client.ErrNoSingleDatastoreSnapshot):
			diags.AddError("Client Error", err.Error())
		}
	}
	return true
}

func (r *vmSnapshotResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data vmSnapshotResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	timeout, _diags := data.Timeouts.Create.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	input := map[string]interface{}{
		"virtualHost": data.VMID.ValueString(),
		"note":        data.Note.ValueString(),
	}
	if utils.IsKnown(data.Retention) {
		input["retention"] = data.Retention.ValueInt32()
	}
	if utils.IsKnown(data.ReplicateToBackup) {
		input["replicateToBackup"] = data.ReplicateToBackup.ValueBool()
	}
	if utils.IsKnown(data.ReplicateToArchive) {
		input["replicateToArchive"] = data.ReplicateToArchive.ValueBool()
	}
	if utils.IsKnown(data.RetentionOnBackup) {
		input["retentionOnBackup"] = data.RetentionOnBackup.ValueInt32()
	}
	if utils.IsKnown(data.RetentionOnArchive) {
		input["retentionOnArchive"] = data.RetentionOnArchive.ValueInt32()
	}
	if utils.IsKnown(data.IsImmutable) {
		input["isImmutable"] = data.IsImmutable.ValueBool()
	}

	var res struct {
		TaskExecution client.NodeGQL
		SnapshotGroup client.NodeGQL
	}
	if err := r.client.DoMutate(
		ctx,
		client.GQLRequest{Query: client.SnapshotQuery, Variables: map[string]interface{}{"input": input}, Operation: "create"},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	data.ID = types.StringValue(res.SnapshotGroup.ID)
	data.SnapshotIDs = types.SetNull(types.StringType)
	data.DatastoreSnapshotID = types.StringNull()
	data.ExpiresAt = types.StringNull()
	if data.Retention.IsUnknown() {
		data.Retention = types.Int32Null()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

	tflog.Info(ctx, fmt.Sprintf("Awaiting vm_snapshot creation task with timeout: %s", timeout.String()))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := r.client.AwaitTask(ctx, res.TaskExecution.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	if !r.refresh(ctx, &data, &resp.Diagnostics) {
		resp.Diagnostics.AddError("Client Error", "snapshot group "+data.ID.ValueString()+" was not found after creation")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *vmSnapshotResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data vmSnapshotResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	timeout, _diags := data.Timeouts.Read.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	found := r.refresh(ctx, &data, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *vmSnapshotResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("timeouts"), timeoutsModel{
		Create: timetypes.NewGoDurationValueFromStringMust("20m"),
		Read:   timetypes.NewGoDurationValueFromStringMust("15s"),
		Update: timetypes.NewGoDurationValueFromStringMust("20m"),
		Delete: timetypes.NewGoDurationValueFromStringMust("20m"),
	})...)
}

func (r *vmSnapshotResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vmSnapshotResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	timeout, _diags := plan.Timeouts.Update.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if utils.HasChangedWith(plan.Retention, state.Retention) {
		group, err := r.client.GetSnapshotGroup(ctx, plan.ID.ValueString(), &client.DoOpts{Diags: &resp.Diagnostics})
		if err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
			return
		}
		if group == nil {
			resp.Diagnostics.AddError("Client Error", "snapshot group "+plan.ID.ValueString()+" was not found")
			return
		}

		for _, snapshotID := range group.Snapshots.GetIDs() {
			var res client.NodeGQL
			if err := r.client.DoMutate(
				ctx,
				client.GQLRequest{
					Query:     client.SnapshotQuery,
					Variables: map[string]interface{}{"snapshot": snapshotID, "retention": plan.Retention.ValueInt32()},
					Operation: "updateRetention",
				},
				&res,
				&client.DoOpts{Diags: &resp.Diagnostics},
			); err != nil {
				resp.Diagnostics.AddError("Client Error", err.Error())
				return
			}
		}
	}

	if !r.refresh(ctx, &plan, &resp.Diagnostics) {
		resp.Diagnostics.AddError("Client Error", "snapshot group "+plan.ID.ValueString()+" was not found")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vmSnapshotResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data vmSnapshotResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	timeout, _diags := data.Timeouts.Delete.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	group, err := r.client.GetSnapshotGroup(ctx, data.ID.ValueString(), &client.DoOpts{Diags: &resp.Diagnostics})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}
	if group == nil {
		return
	}

	var res client.NodeGQL
	if err := r.client.DoMutate(
		ctx,
		client.GQLRequest{
			Query:     client.SnapshotQuery,
			Variables: map[string]interface{}{"snapshots": group.Snapshots.GetIDs()},
			Operation: "delete",
		},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Awaiting vm_snapshot deletion task with timeout: %s", timeout.String()))
	if err := r.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
	}
}
