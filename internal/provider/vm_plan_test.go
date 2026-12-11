// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func probeObj(ty tftypes.Object, vals map[string]tftypes.Value) tftypes.Value {
	m := map[string]tftypes.Value{}
	for name, at := range ty.AttributeTypes {
		if v, ok := vals[name]; ok {
			m[name] = v
		} else {
			m[name] = tftypes.NewValue(at, nil)
		}
	}
	return tftypes.NewValue(ty, m)
}

func probeDisks(ty tftypes.Object, disks ...map[string]tftypes.Value) tftypes.Value {
	list := ty.AttributeTypes["disks"].(tftypes.List)
	diskTy := list.ElementType.(tftypes.Object)
	var out []tftypes.Value
	for i, overrides := range disks {
		base := map[string]tftypes.Value{
			"id":                   tftypes.NewValue(tftypes.String, "disk-"+string(rune('1'+i))),
			"size_gb":              tftypes.NewValue(tftypes.Number, 35),
			"allocation_unit_size": tftypes.NewValue(tftypes.Number, 16384),
		}
		for k, v := range overrides {
			base[k] = v
		}
		out = append(out, probeObj(diskTy, base))
	}
	return tftypes.NewValue(list, out)
}

func probeVM(ty tftypes.Object, nicCount int, nic map[string]tftypes.Value, vm map[string]tftypes.Value) tftypes.Value {
	nicList := ty.AttributeTypes["nics"].(tftypes.List)
	nicTy := nicList.ElementType.(tftypes.Object)
	ipv4Ty := nicTy.AttributeTypes["ipv4"].(tftypes.List)
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	var nics []tftypes.Value
	for i := 0; i < nicCount; i++ {
		base := map[string]tftypes.Value{
			"id": str("nic-1"), "network_id": str("net-1"), "label": str("Network adapter 1"),
			"default_gateway_ip": str("10.0.0.1"),
			"ipv4":               tftypes.NewValue(ipv4Ty, []tftypes.Value{probeObj(ipv4Ty.ElementType.(tftypes.Object), map[string]tftypes.Value{"id": str("ip-1"), "ip": str("10.0.0.5")})}),
			"ipv6":               tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{}),
			"auto_assign_ip":     tftypes.NewValue(tftypes.Bool, true), "use_as_default_gateway": tftypes.NewValue(tftypes.Bool, true),
		}
		for k, v := range nic {
			base[k] = v
		}
		nics = append(nics, probeObj(nicTy, base))
	}
	tmTy := ty.AttributeTypes["timeouts"].(tftypes.Object)
	vals := map[string]tftypes.Value{
		"id": str("vm-1"), "customer_id": str("c"), "domain_id": str("d"), "template_id": str("t"),
		"data_protection_policy_id": str("p"), "project_id": str("pr"), "tier_id": str("ti"),
		"hostname": str("h"), "note": str("n"), "region": str("SWEDEN"), "antivirus": str("NONE"), "cluster_type": str("PRIMARY"),
		"cpu_count": tftypes.NewValue(tftypes.Number, 2), "cores_per_socket": tftypes.NewValue(tftypes.Number, 1),
		"memory_size_gb": tftypes.NewValue(tftypes.Number, 6), "os_disk_size_gb": tftypes.NewValue(tftypes.Number, 100),
		"join_to_domain": tftypes.NewValue(tftypes.Bool, false), "await_deletion_task": tftypes.NewValue(tftypes.Bool, true),
		"allow_restart": tftypes.NewValue(tftypes.Bool, false), "creation_task_id": str("task"),
		"tag_ids":  tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{}),
		"disks":    tftypes.NewValue(ty.AttributeTypes["disks"], []tftypes.Value{}),
		"nics":     tftypes.NewValue(nicList, nics),
		"timeouts": probeObj(tmTy, map[string]tftypes.Value{"create": str("20m"), "read": str("15s"), "update": str("20m"), "delete": str("20m")}),
	}
	for k, v := range vm {
		vals[k] = v
	}
	return probeObj(ty, vals)
}

func configFrom(v tftypes.Value, attrs []*tfprotov6.SchemaAttribute) tftypes.Value {
	var fields map[string]tftypes.Value
	if err := v.As(&fields); err != nil {
		panic(err)
	}
	for _, a := range attrs {
		val, ok := fields[a.Name]
		if !ok || val.IsNull() {
			continue
		}
		if a.Computed && !a.Optional && !a.Required {
			fields[a.Name] = tftypes.NewValue(val.Type(), nil)
			continue
		}
		if a.NestedType == nil {
			continue
		}
		if val.Type().Is(tftypes.List{}) {
			var elements []tftypes.Value
			if err := val.As(&elements); err != nil {
				panic(err)
			}
			for i := range elements {
				elements[i] = configFrom(elements[i], a.NestedType.Attributes)
			}
			fields[a.Name] = tftypes.NewValue(val.Type(), elements)
		} else {
			fields[a.Name] = configFrom(val, a.NestedType.Attributes)
		}
	}
	return tftypes.NewValue(v.Type(), fields)
}

func replacesVM(t *testing.T, prior, planned tftypes.Value, paths []*tftypes.AttributePath) bool {
	t.Helper()
	for _, path := range paths {
		before, _, errBefore := tftypes.WalkAttributePath(prior, path)
		after, _, errAfter := tftypes.WalkAttributePath(planned, path)
		if errBefore != nil || errAfter != nil {
			return true
		}
		b, a := before.(tftypes.Value), after.(tftypes.Value)
		if !a.IsFullyKnown() || !a.Equal(b) {
			return true
		}
	}
	return false
}

func TestVMPlan_ReplacementRules(t *testing.T) {
	ctx := context.Background()
	srv := providerserver.NewProtocol6(New("test")())()
	schemaResp, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	vmSchema := schemaResp.ResourceSchemas["ocp_vm"]
	ty := vmSchema.ValueType().(tftypes.Object)
	dynamic := func(v tftypes.Value) *tfprotov6.DynamicValue {
		d, err := tfprotov6.NewDynamicValue(ty, v)
		require.NoError(t, err)
		return &d
	}
	boolean := func(b bool) tftypes.Value { return tftypes.NewValue(tftypes.Bool, b) }
	identityTy := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"fullname": tftypes.String}}
	identityValue, err := tfprotov6.NewDynamicValue(identityTy, tftypes.NewValue(identityTy, map[string]tftypes.Value{
		"fullname": tftypes.NewValue(tftypes.String, "host.example.local"),
	}))
	require.NoError(t, err)

	oneNIC := probeVM(ty, 1, nil, nil)
	oneDisk := probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil)})
	number := func(n int) tftypes.Value { return tftypes.NewValue(tftypes.Number, n) }
	withDisk := func(overrides map[string]tftypes.Value) tftypes.Value {
		return probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, overrides)})
	}
	tests := []struct {
		name        string
		prior       tftypes.Value
		proposed    tftypes.Value
		wantReplace bool
		wantWarning bool
	}{
		{"auto_assign_ip is only used at creation", oneNIC, probeVM(ty, 1, map[string]tftypes.Value{"auto_assign_ip": boolean(false)}, nil), false, true},
		{"use_as_default_gateway is only used at creation", oneNIC, probeVM(ty, 1, map[string]tftypes.Value{"use_as_default_gateway": boolean(false)}, nil), false, true},
		{"join_to_domain is only used at creation", oneNIC, probeVM(ty, 1, nil, map[string]tftypes.Value{"join_to_domain": boolean(true)}), false, true},
		{"allocation_unit_size is only used at creation", oneDisk, withDisk(map[string]tftypes.Value{"allocation_unit_size": number(65536)}), false, true},
		{"win_disk_letter is only used at creation", oneDisk, withDisk(map[string]tftypes.Value{"win_disk_letter": tftypes.NewValue(tftypes.String, "D")}), false, true},
		{"a different disk size replaces the VM", oneDisk, withDisk(map[string]tftypes.Value{"size_gb": number(40)}), true, false},
		{"removing a disk replaces the VM", probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil, nil)}), oneDisk, true, false},
		{"adding a NIC replaces the VM", oneNIC, probeVM(ty, 2, nil, nil), true, false},
		{"a provider-only attribute changes in place", oneNIC, probeVM(ty, 1, nil, map[string]tftypes.Value{"allow_restart": boolean(true)}), false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			config := configFrom(tc.proposed, vmSchema.Block.Attributes)
			plan, err := srv.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
				TypeName: "ocp_vm", PriorState: dynamic(tc.prior), ProposedNewState: dynamic(tc.proposed), Config: dynamic(config),
			})
			require.NoError(t, err)
			var warnings int
			for _, d := range plan.Diagnostics {
				require.Equal(t, tfprotov6.DiagnosticSeverityWarning, d.Severity, d.Detail)
				warnings++
			}
			require.Equal(t, tc.wantWarning, warnings == 1, "warnings: %d", warnings)

			planned, err := plan.PlannedState.Unmarshal(ty)
			require.NoError(t, err)
			require.Equal(t, tc.wantReplace, replacesVM(t, tc.prior, planned, plan.RequiresReplace))
			if tc.wantReplace {
				return
			}

			apply, err := srv.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
				TypeName: "ocp_vm", PriorState: dynamic(tc.prior), PlannedState: plan.PlannedState, Config: dynamic(config),
				PlannedIdentity: &tfprotov6.ResourceIdentityData{IdentityData: &identityValue},
			})
			require.NoError(t, err)
			require.Empty(t, apply.Diagnostics)
			applied, err := apply.NewState.Unmarshal(ty)
			require.NoError(t, err)
			require.True(t, applied.IsFullyKnown(), "Terraform rejects an applied state that still has unknown values")
			require.True(t, planned.Equal(applied), "the applied state must match the plan, or Terraform reports an inconsistent result")
		})
	}
}
