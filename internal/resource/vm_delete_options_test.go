// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestVMDelete_SendsDeletionOptionsOnlyWhenSet(t *testing.T) {
	configured := vmWithWorkflows(t, types.ListNull(workflowObjectType))
	configured.DeletionDisksRetentionDays = types.Int32Value(7)
	configured.DeletionGracePeriodDays = types.Int32Value(0)
	configured.DecommissionWorkflows = workflowList(t,
		workflowModel{WorkflowID: types.StringValue("wf-1"), ParamsJSON: types.StringValue(`{"a": 1}`), CanFail: types.BoolValue(true)},
	)

	tests := []struct {
		name  string
		model vmResourceModel
		want  map[string]interface{}
	}{
		{
			name:  "everything set",
			model: configured,
			want: map[string]interface{}{
				"virtualHost":    "vm-1",
				"disksRetention": float64(7),
				"gracePeriod":    float64(0),
				"workflowListV2": []interface{}{
					map[string]interface{}{"workflow": "wf-1", "params": map[string]interface{}{"a": float64(1)}, "canFail": true},
				},
			},
		},
		{
			name:  "nothing set",
			model: vmWithWorkflows(t, types.ListNull(workflowObjectType)),
			want:  map[string]interface{}{"virtualHost": "vm-1", "gracePeriod": float64(0)},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var input map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req client.GQLRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.Operation == "delete" {
					input, _ = req.Variables["input"].(map[string]interface{})
				}
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
					"__typename": "VirtualHostDeleteResult", "taskExecution": map[string]interface{}{"id": "task-1"},
				}}})
			}))
			defer server.Close()

			ctx := context.Background()
			r := &vmResource{client: client.New(server.URL, "token", true, false)}
			var schemaResp resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			state := tfsdk.State{Schema: schemaResp.Schema}
			require.False(t, state.Set(ctx, &tc.model).HasError())
			resp := &resource.DeleteResponse{}

			r.Delete(ctx, resource.DeleteRequest{State: state}, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Equal(t, tc.want, input)
		})
	}
}

func TestDeletionDaysAttributes_RejectOutOfRangeValues(t *testing.T) {
	attributes := map[string][]validator.Int32{
		"disks retention": deletionDisksRetentionDaysAttribute().Validators,
		"grace period":    deletionGracePeriodDaysAttribute().Validators,
	}
	for name, validators := range attributes {
		t.Run(name, func(t *testing.T) {
			rejected := func(value int32) bool {
				resp := &validator.Int32Response{}
				for _, v := range validators {
					v.ValidateInt32(context.Background(), validator.Int32Request{Path: path.Root("days"), ConfigValue: types.Int32Value(value)}, resp)
				}
				return resp.Diagnostics.HasError()
			}

			require.False(t, rejected(0))
			require.False(t, rejected(30))
			require.True(t, rejected(31))
			require.True(t, rejected(-1))
		})
	}
}
