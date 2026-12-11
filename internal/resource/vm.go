// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.ResourceWithConfigure = &vmResource{}
var _ resource.ResourceWithImportState = &vmResource{}
var _ resource.ResourceWithModifyPlan = &vmResource{}

// These attributes have no queryable equivalent on the OCP API - they only affect
// how the VM is created (e.g. "join this VM to a domain during setup") and cannot
// be read back. They're preserved as-is on ordinary refresh (never touched by
// intoModel), and seeded with these same defaults on import so that importing a
// VM whose config matches the common/default case produces a no-op plan instead
// of a spurious diff.
const (
	defaultJoinToDomain      = false
	defaultAwaitDeletionTask = true
	defaultAllowRestart      = false
)

func NewVMResource() resource.Resource { return &vmResource{} }

type vmResource struct{ client *client.OCPClient }

func (r *vmResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vm"
}
func (r *vmResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*client.OCPClient)
}
func (r *vmResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Use this resource to manage OCP VirtualHost.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"customer_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"domain_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			// TODO: solve for "latest" template of Distribution?
			"template_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			// TODO: these are technically in-place replacable - blocking for now
			"data_protection_policy_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"tier_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},

			"hostname": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"note": schema.StringAttribute{
				Required: true, // TODO: why is this required in OCP? (cant even empty string)
			},
			"region": schema.StringAttribute{
				Description:   "Allowed values: `SWEDEN`, `NORWAY` & `FINLAND`",
				Required:      true,
				Validators:    []validator.String{stringvalidator.OneOf("SWEDEN", "NORWAY", "FINLAND")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"cpu_count": schema.Int32Attribute{
				Required: true,
			},
			"cores_per_socket": schema.Int32Attribute{
				Optional: true,
				Computed: true,
				Default:  int32default.StaticInt32(1),
			},
			"memory_size_gb": schema.Int32Attribute{
				Required: true,
			},
			"os_disk_size_gb": schema.Int32Attribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int32{int32planmodifier.RequiresReplace(), int32planmodifier.UseStateForUnknown()},
			},
			"antivirus": schema.StringAttribute{
				Description:   "Allowed values: `MCAFEE`, `DEFENDER`, `SYMANTEC`, `FSECURE`, `CORTEX` & `NONE`. Defaults to `NONE`",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("NONE"),
				Validators:    []validator.String{stringvalidator.OneOf("MCAFEE", "DEFENDER", "SYMANTEC", "FSECURE", "CORTEX", "NONE")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"join_to_domain": schema.BoolAttribute{
				Description: "Only used when the VM is created: join the VM to its domain." +
					" Not readable via the OCP API; seeded to its default on import. Changing it later does not recreate the VM.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(defaultJoinToDomain),
			},
			"cluster_type": schema.StringAttribute{
				Description:   "Allowed values: `PRIMARY` & `SECONDARY`. Defaults to `PRIMARY`",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("PRIMARY"),
				Validators:    []validator.String{stringvalidator.OneOf("PRIMARY", "SECONDARY")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"tag_ids": schema.SetAttribute{
				ElementType:   types.StringType,
				Optional:      true,
				Computed:      true,
				Default:       setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"disks": disksAttribute(),
			"nics":  nicsAttribute(),

			"creation_task_id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"await_deletion_task": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(defaultAwaitDeletionTask),
				Description: "Set to await VM deletion task, otherwise VM will be considered deleted immediatelly." +
					" Only use this, if potential new VM does not use the same resources - IPs, hostname, etc." +
					" Not readable via the OCP API; seeded to its default on import.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"allow_restart": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(defaultAllowRestart),
				Description: "Allow OCP restart of VM during resize (lowering cpu/memory)." +
					" Not readable via the OCP API; seeded to its default on import.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"timeouts": timeoutAttribute(ctx, defaultCreateTimeout, defaultReadTimeout, defaultUpdateTimeout, defaultDeleteTimeout),
		},
	}
}

type vmResourceModel struct {
	ID                     types.String `tfsdk:"id"`
	CustomerID             types.String `tfsdk:"customer_id"`
	DomainID               types.String `tfsdk:"domain_id"`
	TemplateID             types.String `tfsdk:"template_id"`
	DataProtectionPolicyID types.String `tfsdk:"data_protection_policy_id"`
	ProjectID              types.String `tfsdk:"project_id"`
	TierID                 types.String `tfsdk:"tier_id"`
	Hostname               types.String `tfsdk:"hostname"`
	Note                   types.String `tfsdk:"note"`
	Region                 types.String `tfsdk:"region"`
	CpuCount               types.Int32  `tfsdk:"cpu_count"`
	CoresPerSocket         types.Int32  `tfsdk:"cores_per_socket"`
	MemorySizeGB           types.Int32  `tfsdk:"memory_size_gb"`
	Antivirus              types.String `tfsdk:"antivirus"`
	ClusterType            types.String `tfsdk:"cluster_type"`
	JoinToDomain           types.Bool   `tfsdk:"join_to_domain"`
	OSDiskSizeGB           types.Int32  `tfsdk:"os_disk_size_gb"`

	Tags  types.Set  `tfsdk:"tag_ids"`
	Disks types.List `tfsdk:"disks"`
	NICS  types.List `tfsdk:"nics"`

	CreationTaskID    types.String  `tfsdk:"creation_task_id"`
	AwaitDeletionTask types.Bool    `tfsdk:"await_deletion_task"`
	AllowRestart      types.Bool    `tfsdk:"allow_restart"`
	Timeouts          timeoutsModel `tfsdk:"timeouts"`
}

func (vm *vmResourceModel) intoModelWithoutCreationUnknown(_ context.Context, data *client.VMGQL) diag.Diagnostics {
	var diags diag.Diagnostics

	vm.ID = types.StringValue(data.ID)
	vm.Antivirus = types.StringValue(data.AntivirusType)
	vm.ClusterType = types.StringValue(data.ClusterType)
	vm.CoresPerSocket = types.Int32Value(data.CoresPerSocket)
	vm.CpuCount = types.Int32Value(data.CpuCount)
	vm.Hostname = types.StringValue(data.Hostname)
	vm.MemorySizeGB = types.Int32Value(data.MemorySizeGB)
	vm.Note = types.StringValue(data.Note)
	vm.Region = types.StringValue(data.Region)

	vm.CustomerID = types.StringValue(data.Customer.ID)
	vm.DataProtectionPolicyID = types.StringValue(data.DataProtectionPolicy.ID)
	vm.DomainID = types.StringValue(data.Domain.ID)
	vm.ProjectID = types.StringValue(data.Project.ID)
	vm.TemplateID = types.StringValue(data.Template.ID)
	vm.TierID = types.StringValue(data.Tier.ID)

	// os_disk_size_gb has no dedicated API field, but the OS disk is one of the
	// entries in localDiskList (identified by its well-known key). If it's ever
	// absent from the response, preserve whatever value is already on vm.
	if osDisk := findOSDisk(data.Disks.GetNodes()); osDisk != nil {
		vm.OSDiskSizeGB = types.Int32Value(osDisk.SizeGB)
	}

	return diags
}

func (vm *vmResourceModel) intoModel(ctx context.Context, data *client.VMGQL) diag.Diagnostics {
	var diags diag.Diagnostics
	diags.Append(vm.intoModelWithoutCreationUnknown(ctx, data)...)

	diags.Append(vm.fromNICsGQL(ctx, data.NetworkInterfaceList, data.IpAddressList.GetNodes())...)
	diags.Append(vm.fromDisksGQL(ctx, data.Disks.GetNodes())...)

	tags, _diags := types.SetValueFrom(ctx, types.StringType, data.Tags.GetIDs())
	vm.Tags = tags
	diags.Append(_diags...)

	return diags
}

func nicsCreateInput(ctx context.Context, nics []nicModel, diags *diag.Diagnostics) []interface{} {
	nicsInput := []interface{}{}
	for _, nic := range nics {
		nicInput := map[string]interface{}{
			"network":             nic.NetworkID.ValueString(),
			"autoAssignIp":        nic.AutoAssignIp.ValueBool(),
			"useAsDefaultGateway": nic.UseAsDefaultGateway.ValueBool(),
		}
		if len(nic.IPv4.Elements()) > 0 {
			ipsTF := make([]ipv4Model, 0, len(nic.IPv4.Elements()))
			diags.Append(nic.IPv4.ElementsAs(ctx, &ipsTF, false)...)
			ips := make([]string, 0, len(nic.IPv4.Elements()))
			for _, ip := range ipsTF {
				ips = append(ips, ip.IP.ValueString())
			}
			nicInput["ipList"] = ips
		}
		nicsInput = append(nicsInput, nicInput)
	}
	return nicsInput
}

func (r *vmResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	createTimeout, _diags := data.Timeouts.Create.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	input := map[string]interface{}{
		"antivirusType":        data.Antivirus.ValueString(),
		"clusterType":          data.ClusterType.ValueString(),
		"coresPerSocket":       data.CoresPerSocket.ValueInt32(),
		"cpuCount":             data.CpuCount.ValueInt32(),
		"customer":             data.CustomerID.ValueString(),
		"dataProtectionPolicy": data.DataProtectionPolicyID.ValueString(),
		"domain":               data.DomainID.ValueString(),
		"hostname":             data.Hostname.ValueString(),
		"joinToDomain":         data.JoinToDomain.ValueBool(),
		"memorySizeGB":         data.MemorySizeGB.ValueInt32(),
		"note":                 data.Note.ValueString(),
		"project":              data.ProjectID.ValueString(),
		"region":               data.Region.ValueString(),
		"skip424Check":         true,
		"template":             data.TemplateID.ValueString(),
		"tier":                 data.TierID.ValueString(),
		"version":              "V2",
		"tagList":              utils.FromTFStringSetToGo(ctx, data.Tags, &resp.Diagnostics),
	}
	if data.Antivirus.ValueString() != "NONE" {
		input["hasAntivirus"] = true
	}
	if utils.IsKnown(data.OSDiskSizeGB) {
		input["osDiskSizeGB"] = data.OSDiskSizeGB.ValueInt32()
	}
	if len(data.NICS.Elements()) > 0 {
		nics := make([]nicModel, 0, len(data.NICS.Elements()))
		resp.Diagnostics.Append(data.NICS.ElementsAs(ctx, &nics, false)...)
		input["interfaceList"] = nicsCreateInput(ctx, nics, &resp.Diagnostics)
	}
	if len(data.Disks.Elements()) > 0 {
		disks := make([]diskModel, 0, len(data.Disks.Elements()))
		resp.Diagnostics.Append(data.Disks.ElementsAs(ctx, &disks, false)...)

		disksInput := []interface{}{}
		for _, disk := range disks {
			disksInput = append(disksInput, disk.toInput())
		}
		input["localDiskList"] = disksInput
	}

	if resp.Diagnostics.HasError() {
		return
	}

	var res struct {
		VirtualHost   client.VMGQL
		TaskExecution struct{ ID string }
	}
	if err := r.client.DoMutate(
		ctx,
		client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"input": input}, Operation: "create"},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	resp.Diagnostics.Append(data.intoModelWithoutCreationUnknown(ctx, &res.VirtualHost)...)
	data.CreationTaskID = types.StringValue(res.TaskExecution.ID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

	tflog.Info(ctx, fmt.Sprintf("Awaiting VM creation task with timeout: %s", createTimeout.String()))
	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()
	if err := r.client.AwaitTask(ctx, res.TaskExecution.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
	}

	// Refresh data, that are available only after creation
	var resRead struct{ Data client.VMGQL }
	if err := r.client.Do(
		ctx,
		client.GQLRequest{
			Query:     client.VMQuery,
			Variables: map[string]interface{}{"id": data.ID.ValueString()},
			Operation: "get",
		},
		&resRead,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	resp.Diagnostics.Append(data.intoModel(ctx, &resRead.Data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *vmResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	timeout, _diags := data.Timeouts.Read.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var res struct{ Data client.VMGQL }
	if err := r.client.Do(
		ctx,
		client.GQLRequest{
			Query:     client.VMQuery,
			Variables: map[string]interface{}{"id": data.ID.ValueString()},
			Operation: "get",
		},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	resp.Diagnostics.Append(data.intoModel(ctx, &res.Data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *vmResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)

	// join_to_domain, await_deletion_task & allow_restart cannot be recovered from
	// the API (see the constants' doc comment above). Seed them with their schema
	// defaults instead of leaving them null, so the subsequent Read - which never
	// touches them - produces a no-op plan for the common case where the config
	// also relies on those defaults, rather than a spurious diff.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("join_to_domain"), types.BoolValue(defaultJoinToDomain))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("await_deletion_task"), types.BoolValue(defaultAwaitDeletionTask))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("allow_restart"), types.BoolValue(defaultAllowRestart))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("timeouts"), defaultTimeoutsValue(defaultCreateTimeout, defaultReadTimeout, defaultUpdateTimeout, defaultDeleteTimeout))...)
}

func (r *vmResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var planJoin, stateJoin types.Bool
	var planNICs, stateNICs types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("join_to_domain"), &planJoin)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("join_to_domain"), &stateJoin)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("nics"), &planNICs)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("nics"), &stateNICs)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var changed []string
	if utils.HasChangedWith(planJoin, stateJoin) {
		changed = append(changed, "join_to_domain")
	}
	if utils.IsKnown(planNICs) && utils.IsKnown(stateNICs) {
		var planNIC, stateNIC []nicModel
		resp.Diagnostics.Append(planNICs.ElementsAs(ctx, &planNIC, false)...)
		resp.Diagnostics.Append(stateNICs.ElementsAs(ctx, &stateNIC, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		for i := 0; i < len(planNIC) && i < len(stateNIC); i++ {
			if utils.HasChangedWith(planNIC[i].AutoAssignIp, stateNIC[i].AutoAssignIp) {
				changed = append(changed, fmt.Sprintf("nics[%d].auto_assign_ip", i))
			}
			if utils.HasChangedWith(planNIC[i].UseAsDefaultGateway, stateNIC[i].UseAsDefaultGateway) {
				changed = append(changed, fmt.Sprintf("nics[%d].use_as_default_gateway", i))
			}
		}
	}

	var planDisks, stateDisks types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("disks"), &planDisks)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("disks"), &stateDisks)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if utils.IsKnown(planDisks) && utils.IsKnown(stateDisks) {
		var planDisk, stateDisk []diskModel
		resp.Diagnostics.Append(planDisks.ElementsAs(ctx, &planDisk, false)...)
		resp.Diagnostics.Append(stateDisks.ElementsAs(ctx, &stateDisk, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		for i := 0; i < len(planDisk) && i < len(stateDisk); i++ {
			if valueChanged(planDisk[i].AllocationUnitSize, stateDisk[i].AllocationUnitSize) {
				changed = append(changed, fmt.Sprintf("disks[%d].allocation_unit_size", i))
			}
			if valueChanged(planDisk[i].WinDiskLetter, stateDisk[i].WinDiskLetter) {
				changed = append(changed, fmt.Sprintf("disks[%d].win_disk_letter", i))
			}
		}
	}
	if len(changed) == 0 {
		return
	}

	resp.Diagnostics.AddWarning(
		"Creation-only attribute changed",
		fmt.Sprintf(
			"%s only applies when the VM is created. The new value is recorded, but it has no effect on the existing VM."+
				" To apply it, recreate the VM, for example with `terraform apply -replace=<address>`.",
			strings.Join(changed, ", "),
		),
	)
}

func (r *vmResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state vmResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	timeout, _diags := plan.Timeouts.Update.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	needsRefresh := false

	cpuChanged := utils.HasChangedWith(plan.CpuCount, state.CpuCount)
	coresChanged := utils.HasChangedWith(plan.CoresPerSocket, state.CoresPerSocket)
	memoryChanged := utils.HasChangedWith(plan.MemorySizeGB, state.MemorySizeGB)
	if cpuChanged || coresChanged || memoryChanged {
		needsRefresh = true
		input := map[string]interface{}{
			"virtualHost":  plan.ID.ValueString(),
			"allowRestart": plan.AllowRestart.ValueBool(),
		}
		if cpuChanged {
			input["cpuCount"] = plan.CpuCount.ValueInt32()
		}
		if coresChanged {
			input["coresPerSocket"] = plan.CoresPerSocket.ValueInt32()
		}
		if memoryChanged {
			input["memorySizeGB"] = plan.MemorySizeGB.ValueInt32()
		}

		var res struct{ ID string }
		if err := r.client.DoMutate(
			ctx,
			client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"input": input}, Operation: "resize"},
			&res,
			&client.DoOpts{Diags: &resp.Diagnostics},
		); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
			return
		}

		tflog.Info(ctx, fmt.Sprintf("Awaiting VM resize task with timeout: %s", timeout.String()))
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := r.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
		}
	}

	if utils.HasChangedWith(plan.Note, state.Note) {
		needsRefresh = true
		input := map[string]interface{}{
			"virtualHost": plan.ID.ValueString(),
			"note":        plan.Note.ValueString(),
		}
		if err := r.client.DoMutate(
			ctx,
			client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"input": input}, Operation: "update"},
			nil,
			&client.DoOpts{Diags: &resp.Diagnostics},
		); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
			return
		}
	}

	var planNICs, stateNICs []nicModel
	resp.Diagnostics.Append(plan.NICS.ElementsAs(ctx, &planNICs, false)...)
	resp.Diagnostics.Append(state.NICS.ElementsAs(ctx, &stateNICs, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if len(planNICs) > len(stateNICs) {
		needsRefresh = true
		input := map[string]interface{}{
			"virtualHost":   plan.ID.ValueString(),
			"interfaceList": nicsCreateInput(ctx, planNICs[len(stateNICs):], &resp.Diagnostics),
		}
		if resp.Diagnostics.HasError() {
			return
		}

		var res struct{ ID string }
		if err := r.client.DoMutate(
			ctx,
			client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"input": input}, Operation: "addNICs"},
			&res,
			&client.DoOpts{Diags: &resp.Diagnostics},
		); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
			return
		}

		tflog.Info(ctx, fmt.Sprintf("Awaiting VM NIC addition task with timeout: %s", timeout.String()))
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := r.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
			resp.Diagnostics.AddError("Client Error", err.Error())
		}
	}

	extendDisks, createDisks, diskDiags := diskMutationInputs(ctx, plan.Disks, state.Disks)
	resp.Diagnostics.Append(diskDiags...)
	if diskDiags.HasError() {
		return
	}
	if len(extendDisks) > 0 && !resp.Diagnostics.HasError() {
		needsRefresh = true
		input := map[string]interface{}{"localDiskList": extendDisks}
		if !r.awaitDiskMutation(ctx, "extendDisks", input, timeout, &resp.Diagnostics) {
			return
		}
	}
	if len(createDisks) > 0 && !resp.Diagnostics.HasError() {
		needsRefresh = true
		input := map[string]interface{}{"virtualHost": plan.ID.ValueString(), "localDiskList": createDisks}
		if !r.awaitDiskMutation(ctx, "createDisks", input, timeout, &resp.Diagnostics) {
			return
		}
	}

	if !needsRefresh {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		return
	}
	var res struct{ Data client.VMGQL }
	if err := r.client.Do(
		ctx,
		client.GQLRequest{
			Query:     client.VMQuery,
			Variables: map[string]interface{}{"id": plan.ID.ValueString()},
			Operation: "get",
		},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}
	resp.Diagnostics.Append(plan.intoModel(ctx, &res.Data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vmResource) awaitDiskMutation(ctx context.Context, operation string, input map[string]interface{}, timeout time.Duration, diags *diag.Diagnostics) bool {
	var res struct{ ID string }
	if err := r.client.DoMutate(
		ctx,
		client.GQLRequest{Query: client.VMQuery, Variables: map[string]interface{}{"input": input}, Operation: operation},
		&res,
		&client.DoOpts{Diags: diags},
	); err != nil {
		diags.AddError("Client Error", err.Error())
		return false
	}

	tflog.Info(ctx, fmt.Sprintf("Awaiting VM disk task %s with timeout: %s", operation, timeout.String()))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := r.client.AwaitTask(ctx, res.ID, &client.DoOpts{Diags: diags}); err != nil {
		diags.AddError("Client Error", err.Error())
		return false
	}
	return true
}

func (r *vmResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data vmResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	deleteTimeout, _diags := data.Timeouts.Delete.ValueGoDuration()
	resp.Diagnostics.Append(_diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	var res struct {
		TaskExecution struct {
			ID              string
			VirtualHostList client.ConnectionNodeGQL
		}
	}
	err := r.client.DoMutate(
		ctx,
		client.GQLRequest{
			Query:     client.VMQuery,
			Variables: map[string]interface{}{"id": data.ID.ValueString()},
			Operation: "delete",
		},
		&res,
		&client.DoOpts{Diags: &resp.Diagnostics},
	)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	if !data.AwaitDeletionTask.ValueBool() {
		return
	}

	tflog.Info(ctx, fmt.Sprintf("Awaiting VM deletion task with timeout: %s", deleteTimeout.String()))
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()
	if err := r.client.AwaitTask(ctx, res.TaskExecution.ID, &client.DoOpts{Diags: &resp.Diagnostics}); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
	}
}
