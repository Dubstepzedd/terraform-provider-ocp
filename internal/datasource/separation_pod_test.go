// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func connection(ids ...string) map[string]interface{} {
	edges := []interface{}{}
	for _, id := range ids {
		edges = append(edges, map[string]interface{}{"node": map[string]interface{}{"id": id}})
	}
	return map[string]interface{}{"edges": edges}
}

func TestSeparationPodDataSource_SendsTheLookupAndMapsTheAnswer(t *testing.T) {
	tests := []struct {
		name          string
		config        map[string]string
		answer        map[string]interface{}
		wantVariables map[string]interface{}
		check         func(t *testing.T, got separationPodDataSourceModel)
	}{
		{
			name:   "by name and customer",
			config: map[string]string{"name": "example-pod", "customer_id": "cust-1"},
			answer: map[string]interface{}{
				"id": "sp-1", "name": "example-pod", "note": "n", "solutionType": "OCP", "customer": map[string]interface{}{"id": "cust-1"},
				"allowSharedPrimaryCluster": true, "allowSharedSecondaryCluster": false,
				"addNewDataProtectionPolicies": false, "addNewDedicatedClusters": true, "addNewDomains": false, "addNewNetworks": false,
				"addNewTiers": false, "addNewOsDistributions": false, "addNewPatchingWindows": false, "addNewWorkflows": true,
				"osDistributionList":       []string{"RHEL_9"},
				"dataProtectionPolicyList": connection("dp-1"),
				"dedicatedClusterList":     connection("cl-1", "cl-2"),
				"domainList":               connection("dom-1"),
				"networkList":              connection("net-1", "net-2"),
				"patchingWindowList":       connection("pw-1"),
				"tierList":                 connection("tier-1"),
				"workflowList":             connection("wf-1"),
			},
			wantVariables: map[string]interface{}{"filters": map[string]interface{}{
				"name":     map[string]interface{}{"exact": "example-pod"},
				"customer": map[string]interface{}{"id": map[string]interface{}{"exact": "cust-1"}},
			}},
			check: func(t *testing.T, got separationPodDataSourceModel) {
				ids := func(values ...string) types.Set {
					elements := make([]attr.Value, len(values))
					for i, v := range values {
						elements[i] = types.StringValue(v)
					}
					return types.SetValueMust(types.StringType, elements)
				}
				require.Equal(t, separationPodDataSourceModel{
					ID:                           types.StringValue("sp-1"),
					Name:                         types.StringValue("example-pod"),
					CustomerID:                   types.StringValue("cust-1"),
					Note:                         types.StringValue("n"),
					Solution:                     types.StringValue("OCP"),
					AllowSharedPrimaryCluster:    types.BoolValue(true),
					AllowSharedSecondaryCluster:  types.BoolValue(false),
					AddNewDataProtectionPolicies: types.BoolValue(false),
					AddNewDedicatedClusters:      types.BoolValue(true),
					AddNewDomains:                types.BoolValue(false),
					AddNewNetworks:               types.BoolValue(false),
					AddNewOsDistributions:        types.BoolValue(false),
					AddNewPatchingWindows:        types.BoolValue(false),
					AddNewWorkflows:              types.BoolValue(true),
					AddNewTiers:                  types.BoolValue(false),
					OSDistributions:              ids("RHEL_9"),
					DataProtectionPolicyIDs:      ids("dp-1"),
					DedicatedClusterIDs:          ids("cl-1", "cl-2"),
					DomainIDs:                    ids("dom-1"),
					NetworkIDs:                   ids("net-1", "net-2"),
					PatchingWindowIDs:            ids("pw-1"),
					TierIDs:                      ids("tier-1"),
					WorkflowIDs:                  ids("wf-1"),
				}, got)
			},
		},
		{
			name:   "by id, with nothing attached",
			config: map[string]string{"id": "sp-2"},
			answer: map[string]interface{}{
				"id": "sp-2", "name": "example-empty-pod", "note": "", "solutionType": "CAAS", "customer": map[string]interface{}{"id": "cust-1"},
				"osDistributionList":       []string{},
				"dataProtectionPolicyList": connection(), "dedicatedClusterList": connection(), "domainList": connection(),
				"networkList": connection(), "patchingWindowList": connection(), "tierList": connection(), "workflowList": connection(),
			},
			wantVariables: map[string]interface{}{"filters": map[string]interface{}{"id": map[string]interface{}{"exact": "sp-2"}}},
			check: func(t *testing.T, got separationPodDataSourceModel) {
				require.Equal(t, "example-empty-pod", got.Name.ValueString())
				require.Equal(t, "cust-1", got.CustomerID.ValueString())
				require.Equal(t, "CAAS", got.Solution.ValueString())
				require.False(t, got.NetworkIDs.IsNull())
				require.Empty(t, got.NetworkIDs.Elements())
				require.False(t, got.OSDistributions.IsNull())
				require.Empty(t, got.OSDistributions.Elements())
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			variables, state := readLookup(t, &separationPodDataSource{}, tc.config, tc.answer)

			require.Equal(t, tc.wantVariables, variables)
			var got separationPodDataSourceModel
			require.False(t, state.Get(context.Background(), &got).HasError())
			tc.check(t, got)
		})
	}
}
