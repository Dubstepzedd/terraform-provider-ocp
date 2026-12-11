// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// osDiskKey identifies the VM's OS ("C:") disk within localDiskList; it's
// excluded from the `disks` attribute and instead surfaced via os_disk_size_gb.
const osDiskKey int32 = 2000

// defaultAllocationUnitSize mirrors the schema Default below. It's reused when
// reconstructing a disk that has no matching prior state entry (e.g. on import),
// since allocation_unit_size has no API equivalent to read back.
const defaultAllocationUnitSize int32 = 16384

func disksAttribute() schema.ListNestedAttribute {
	// TODO: Make this into Map with Label key?
	return schema.ListNestedAttribute{
		Description: "Disks in addition to the OS disk. Adding disks at the end of the list and increasing `size_gb`" +
			" are applied in place. Removing, reordering or shrinking a disk recreates the VM.",
		Optional: true,
		Computed: true,
		Default:  listdefault.StaticValue(types.ListValueMust(diskObjectType, []attr.Value{})),
		PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplaceIf(
			replaceWhenDisksRemoved,
			"Terraform will destroy and recreate the resource if a disk is removed.",
			"Terraform will destroy and recreate the resource if a disk is removed.",
		)},
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					Computed:      true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
				},
				"size_gb": schema.Int32Attribute{
					Description: "Increasing the size extends the disk in place. Decreasing it recreates the VM.",
					Required:    true,
					PlanModifiers: []planmodifier.Int32{int32planmodifier.RequiresReplaceIf(
						replaceWhenDiskShrinks,
						"Terraform will destroy and recreate the resource if a disk is shrunk.",
						"Terraform will destroy and recreate the resource if a disk is shrunk.",
					)},
				},
				"allocation_unit_size": schema.Int32Attribute{
					Description: "Only used when the disk is created (NTFS allocation unit size, Windows only)." +
						" Not readable via the OCP API; seeded to its default on import. Changing it later does not recreate the VM.",
					Optional: true,
					Computed: true,
					Default:  int32default.StaticInt32(defaultAllocationUnitSize),
				},
				"win_disk_letter": schema.StringAttribute{
					Description: "Only used when the disk is created (drive letter, Windows only)." +
						" Not readable via the OCP API; unset on import. Changing it later does not recreate the VM.",
					Optional:   true,
					Validators: []validator.String{stringvalidator.LengthAtMost(1)},
				},
			},
		},
	}
}

var diskObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"id":                   types.StringType,
		"size_gb":              types.Int32Type,
		"allocation_unit_size": types.Int32Type,
		"win_disk_letter":      types.StringType,
	},
}

type diskModel struct {
	ID                 types.String `tfsdk:"id"`
	SizeGB             types.Int32  `tfsdk:"size_gb"`
	AllocationUnitSize types.Int32  `tfsdk:"allocation_unit_size"`
	WinDiskLetter      types.String `tfsdk:"win_disk_letter"`
}

func replaceWhenDisksRemoved(_ context.Context, req planmodifier.ListRequest, resp *listplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = req.PlanValue.IsUnknown() || len(req.PlanValue.Elements()) < len(req.StateValue.Elements())
}

func replaceWhenDiskShrinks(_ context.Context, req planmodifier.Int32Request, resp *int32planmodifier.RequiresReplaceIfFuncResponse) {
	if req.StateValue.IsNull() {
		return
	}
	resp.RequiresReplace = req.PlanValue.IsUnknown() || req.PlanValue.ValueInt32() < req.StateValue.ValueInt32()
}

func (disk diskModel) toInput() map[string]interface{} {
	return map[string]interface{}{
		"sizeGB":             disk.SizeGB.ValueInt32(),
		"allocationUnitSize": disk.AllocationUnitSize.ValueInt32(),
		"winDiskLetter":      disk.WinDiskLetter.ValueString(),
	}
}

func diskMutationInputs(ctx context.Context, plan, state types.List) (extend, create []interface{}, diags diag.Diagnostics) {
	var planDisks, stateDisks []diskModel
	diags.Append(plan.ElementsAs(ctx, &planDisks, false)...)
	diags.Append(state.ElementsAs(ctx, &stateDisks, false)...)
	if diags.HasError() {
		return nil, nil, diags
	}

	for i, disk := range planDisks {
		switch {
		case i >= len(stateDisks):
			create = append(create, disk.toInput())
		case disk.SizeGB.ValueInt32() > stateDisks[i].SizeGB.ValueInt32():
			extend = append(extend, map[string]interface{}{
				"localDisk": stateDisks[i].ID.ValueString(),
				"sizeGB":    disk.SizeGB.ValueInt32(),
			})
		}
	}
	return extend, create, diags
}

func valueChanged(plan, state attr.Value) bool {
	return !plan.IsUnknown() && !plan.Equal(state)
}

// findOSDisk returns the OS disk entry from a VM's localDiskList, or nil if
// absent.
func findOSDisk(disks []*client.DiskGQL) *client.DiskGQL {
	for _, disk := range disks {
		if disk.Key == osDiskKey {
			return disk
		}
	}
	return nil
}

func (disk *diskModel) intoModel(_ context.Context, data *client.DiskGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	disk.ID = types.StringValue(data.ID)
	disk.SizeGB = types.Int32Value(data.SizeGB)

	return diags
}

func (vm *vmResourceModel) fromDisksGQL(ctx context.Context, data []*client.DiskGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	current_disks := make([]diskModel, 0, len(vm.Disks.Elements()))
	diags.Append(vm.Disks.ElementsAs(ctx, &current_disks, false)...)
	if diags.HasError() {
		return diags
	}

	disks := make([]diskModel, 0, len(data))
	matched := make(map[int]struct{}, len(current_disks))
	// TODO: this does not respect the orders now!
	for _, diskGQL := range data {
		if diskGQL.Key == osDiskKey {
			continue
		}

		var disk *diskModel
		for idx, current_nic := range current_disks {
			// Attempting to match to current state, so that _wo arguments are preserved
			// TODO: we need something better here
			if _, ok := matched[idx]; ok {
				continue
			}
			if diskGQL.ID == current_nic.ID.ValueString() || current_nic.SizeGB.ValueInt32() == diskGQL.SizeGB {
				disk = &current_nic
				matched[idx] = struct{}{}
				break
			}
		}
		if disk == nil {
			// No prior state to preserve _wo arguments from (e.g. this is an
			// import). allocation_unit_size has no API equivalent, so fall back
			// to the schema default rather than leaving it null - that keeps a
			// plan matching the common/default config a no-op instead of a
			// diff. win_disk_letter has no default and is left unset; a config
			// specifying it post-import shows a change and a plan warning, but
			// does not force a replace.
			disk = &diskModel{AllocationUnitSize: types.Int32Value(defaultAllocationUnitSize)}
		}
		diags.Append(disk.intoModel(ctx, diskGQL)...)
		disks = append(disks, *disk)
	}
	diskList, diag := types.ListValueFrom(ctx, diskObjectType, disks)
	diags.Append(diag...)
	vm.Disks = diskList

	return diags
}
