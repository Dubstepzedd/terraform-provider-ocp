// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func deletionDisksRetentionDaysAttribute() schema.Int32Attribute {
	return schema.Int32Attribute{
		Optional: true,
		Description: "Days the disks of the VM are kept in the primary site after the VM is deleted, between 0 and 30." +
			" Only used when the VM is deleted and never read back from OCP: when unset, the OCP default applies" +
			" (2 days at the time of writing), and importing a VM leaves it unset.",
		Validators: []validator.Int32{int32validator.Between(0, 30)},
	}
}

func deletionGracePeriodDaysAttribute() schema.Int32Attribute {
	return schema.Int32Attribute{
		Optional: true,
		Description: "Days of grace period for the decommission of the VM when it is deleted, between 0 and 30." +
			" Only used when the VM is deleted and never read back from OCP: when unset, the provider sends 0," +
			" and importing a VM leaves it unset.",
		Validators: []validator.Int32{int32validator.Between(0, 30)},
	}
}

func decommissionWorkflowsAttribute() schema.ListNestedAttribute {
	attribute := workflowsAttribute()
	attribute.Description = "Workflows to run on the VM when it is deleted, in this order. OCP inserts the mandatory" +
		" decommission workflows at the start of the list by itself. Only used when the VM is deleted and never read" +
		" back from OCP: the value is kept as configured and importing a VM leaves it unset."
	attribute.PlanModifiers = nil
	return attribute
}

func (vm *vmResourceModel) deleteInput(ctx context.Context, diags *diag.Diagnostics) map[string]interface{} {
	input := map[string]interface{}{"virtualHost": vm.ID.ValueString(), "gracePeriod": int32(0)}
	if utils.IsKnown(vm.DeletionDisksRetentionDays) {
		input["disksRetention"] = vm.DeletionDisksRetentionDays.ValueInt32()
	}
	if utils.IsKnown(vm.DeletionGracePeriodDays) {
		input["gracePeriod"] = vm.DeletionGracePeriodDays.ValueInt32()
	}
	if len(vm.DecommissionWorkflows.Elements()) > 0 {
		input["workflowListV2"] = workflowsInput(ctx, vm.DecommissionWorkflows, diags)
	}
	return input
}
