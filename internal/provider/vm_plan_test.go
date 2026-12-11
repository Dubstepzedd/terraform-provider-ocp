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

func probeNICs(ty tftypes.Object, nics ...map[string]tftypes.Value) tftypes.Value {
	nicList := ty.AttributeTypes["nics"].(tftypes.List)
	nicTy := nicList.ElementType.(tftypes.Object)
	ipv4Ty := nicTy.AttributeTypes["ipv4"].(tftypes.List)
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	var out []tftypes.Value
	for _, overrides := range nics {
		base := map[string]tftypes.Value{
			"id": str("nic-1"), "network_id": str("net-1"), "label": str("Network adapter 1"),
			"default_gateway_ip": str("10.0.0.1"),
			"ipv4":               tftypes.NewValue(ipv4Ty, []tftypes.Value{probeObj(ipv4Ty.ElementType.(tftypes.Object), map[string]tftypes.Value{"id": str("ip-1"), "ip": str("10.0.0.5")})}),
			"ipv6":               tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, []tftypes.Value{}),
			"auto_assign_ip":     tftypes.NewValue(tftypes.Bool, true), "use_as_default_gateway": tftypes.NewValue(tftypes.Bool, true),
		}
		for k, v := range overrides {
			base[k] = v
		}
		out = append(out, probeObj(nicTy, base))
	}
	return tftypes.NewValue(nicList, out)
}

func probeVM(ty tftypes.Object, nicCount int, nic map[string]tftypes.Value, vm map[string]tftypes.Value) tftypes.Value {
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	nics := make([]map[string]tftypes.Value, nicCount)
	for i := range nics {
		nics[i] = nic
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
		"nics":     probeNICs(ty, nics...),
		"timeouts": probeObj(tmTy, map[string]tftypes.Value{"create": str("20m"), "read": str("15s"), "update": str("20m"), "delete": str("20m")}),
	}
	for k, v := range vm {
		vals[k] = v
	}
	return probeObj(ty, vals)
}

func configFrom(v tftypes.Value, attrs []*tfprotov6.SchemaAttribute) tftypes.Value {
	var shared map[string]tftypes.Value
	if err := v.As(&shared); err != nil {
		panic(err)
	}
	fields := make(map[string]tftypes.Value, len(shared))
	for name, val := range shared {
		fields[name] = val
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
			var shared []tftypes.Value
			if err := val.As(&shared); err != nil {
				panic(err)
			}
			elements := append([]tftypes.Value(nil), shared...)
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

func diskList(vm tftypes.Value) tftypes.Value {
	var fields map[string]tftypes.Value
	if err := vm.As(&fields); err != nil {
		panic(err)
	}
	return fields["disks"]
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

	oneNIC := probeVM(ty, 1, nil, nil)
	oneDisk := probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil)})
	number := func(n int) tftypes.Value { return tftypes.NewValue(tftypes.Number, n) }
	newDisk := map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, nil), "size_gb": number(50)}
	withDisk := func(overrides map[string]tftypes.Value) tftypes.Value {
		return probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, overrides)})
	}
	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	nicTy := ty.AttributeTypes["nics"].(tftypes.List).ElementType.(tftypes.Object)
	newNIC := map[string]tftypes.Value{"network_id": str("net-2")}
	for _, name := range []string{"id", "label", "default_gateway_ip", "ipv4", "ipv6", "auto_assign_ip", "use_as_default_gateway"} {
		newNIC[name] = tftypes.NewValue(nicTy.AttributeTypes[name], nil)
	}
	withNICs := func(nics ...map[string]tftypes.Value) tftypes.Value {
		return probeVM(ty, 0, nil, map[string]tftypes.Value{"nics": probeNICs(ty, nics...)})
	}
	secondNIC := map[string]tftypes.Value{"id": str("nic-2"), "network_id": str("net-2")}
	tests := []struct {
		name        string
		prior       tftypes.Value
		proposed    tftypes.Value
		wantReplace bool
		wantWarning bool
		callsAPI    bool
	}{
		{"auto_assign_ip is only used at creation", oneNIC, probeVM(ty, 1, map[string]tftypes.Value{"auto_assign_ip": boolean(false)}, nil), false, true, false},
		{"use_as_default_gateway is only used at creation", oneNIC, probeVM(ty, 1, map[string]tftypes.Value{"use_as_default_gateway": boolean(false)}, nil), false, true, false},
		{"join_to_domain is only used at creation", oneNIC, probeVM(ty, 1, nil, map[string]tftypes.Value{"join_to_domain": boolean(true)}), false, true, false},
		{"allocation_unit_size is only used at creation", oneDisk, withDisk(map[string]tftypes.Value{"allocation_unit_size": number(65536)}), false, true, false},
		{"win_disk_letter is only used at creation", oneDisk, withDisk(map[string]tftypes.Value{"win_disk_letter": tftypes.NewValue(tftypes.String, "D")}), false, true, false},
		{"growing a disk extends it in place", oneDisk, withDisk(map[string]tftypes.Value{"size_gb": number(40)}), false, false, true},
		{"shrinking a disk replaces the VM", withDisk(map[string]tftypes.Value{"size_gb": number(40)}), oneDisk, true, false, false},
		{"removing a disk replaces the VM", probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil, nil)}), oneDisk, true, false, false},
		{"appending a disk adds it in place", oneDisk, probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil, newDisk)}), false, false, true},
		{"appending a disk of unknown size adds it in place", oneDisk, probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil, map[string]tftypes.Value{"id": newDisk["id"], "size_gb": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)})}), false, false, true},
		{"reordering disks replaces the VM", probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, nil, map[string]tftypes.Value{"size_gb": number(40)})}), probeVM(ty, 1, nil, map[string]tftypes.Value{"disks": probeDisks(ty, map[string]tftypes.Value{"size_gb": number(40)}, map[string]tftypes.Value{"size_gb": number(35)})}), true, false, false},
		{"appending a NIC updates the VM in place", oneNIC, withNICs(nil, newNIC), false, false, false},
		{"adding a NIC to a VM without NICs replaces the VM", withNICs(), withNICs(newNIC), true, false, false},
		{"removing a NIC replaces the VM", withNICs(nil, secondNIC), oneNIC, true, false, false},
		{"reordering NICs replaces the VM", withNICs(nil, secondNIC), withNICs(map[string]tftypes.Value{"network_id": str("net-2")}, map[string]tftypes.Value{"id": str("nic-2"), "network_id": str("net-1")}), true, false, false},
		{"a different network on an existing NIC replaces the VM", oneNIC, probeVM(ty, 1, map[string]tftypes.Value{"network_id": str("net-2")}, nil), true, false, false},
		{"a different IPv4 address on an existing NIC replaces the VM", oneNIC, withNICs(map[string]tftypes.Value{"ipv4": tftypes.NewValue(nicTy.AttributeTypes["ipv4"], []tftypes.Value{probeObj(nicTy.AttributeTypes["ipv4"].(tftypes.List).ElementType.(tftypes.Object), map[string]tftypes.Value{"id": str("ip-1"), "ip": str("10.0.0.9")})})}), true, false, false},
		{"a provider-only attribute changes in place", oneNIC, probeVM(ty, 1, nil, map[string]tftypes.Value{"allow_restart": boolean(true)}), false, false, false},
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
			if tc.callsAPI {
				var priorDisks, plannedDisks []tftypes.Value
				require.NoError(t, diskList(tc.prior).As(&priorDisks))
				require.NoError(t, diskList(planned).As(&plannedDisks))
				for i, disk := range plannedDisks {
					var fields map[string]tftypes.Value
					require.NoError(t, disk.As(&fields))
					if i < len(priorDisks) {
						var priorFields map[string]tftypes.Value
						require.NoError(t, priorDisks[i].As(&priorFields))
						require.True(t, fields["id"].Equal(priorFields["id"]), "disk %d keeps its id", i)
					} else {
						require.False(t, fields["id"].IsKnown(), "appended disk %d gets its id at apply", i)
					}
				}
				return
			}
			if !planned.IsFullyKnown() {
				var unknown []string
				require.NoError(t, tftypes.Walk(planned, func(p *tftypes.AttributePath, v tftypes.Value) (bool, error) {
					if !v.IsKnown() {
						unknown = append(unknown, p.String())
					}
					return true, nil
				}))
				var want []string
				for _, name := range []string{"id", "label", "default_gateway_ip", "ipv4", "ipv6"} {
					want = append(want, tftypes.NewAttributePath().WithAttributeName("nics").WithElementKeyInt(1).WithAttributeName(name).String())
				}
				require.ElementsMatch(t, want, unknown)
				return
			}

			apply, err := srv.ApplyResourceChange(ctx, &tfprotov6.ApplyResourceChangeRequest{
				TypeName: "ocp_vm", PriorState: dynamic(tc.prior), PlannedState: plan.PlannedState, Config: dynamic(config),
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
