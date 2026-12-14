// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package action

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

type recordedCall struct {
	Operation string
	Variables map[string]interface{}
}

type fakeAPI struct {
	mu          sync.Mutex
	calls       []recordedCall
	datastore   []string
	taskState   string
	statuses    []interface{}
	mutationRes map[string]interface{}
}

func (a *fakeAPI) callsOf(operation string) []recordedCall {
	a.mu.Lock()
	defer a.mu.Unlock()
	var calls []recordedCall
	for _, call := range a.calls {
		if call.Operation == operation {
			calls = append(calls, call)
		}
	}
	return calls
}

func newFakeAPI(t *testing.T, datastore []string, mutationRes map[string]interface{}) (*fakeAPI, *client.OCPClient) {
	t.Helper()
	api := &fakeAPI{datastore: datastore, taskState: "SUCCESS", mutationRes: mutationRes}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gqlReq))

		api.mu.Lock()
		api.calls = append(api.calls, recordedCall{Operation: gqlReq.Operation, Variables: gqlReq.Variables})
		api.mu.Unlock()

		var data interface{}
		switch gqlReq.Operation {
		case "":
			data = map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-1", "state": api.taskState}}
		case "status":
			api.mu.Lock()
			status := api.statuses[0]
			if len(api.statuses) > 1 {
				api.statuses = api.statuses[1:]
			}
			api.mu.Unlock()
			data = map[string]interface{}{"data": status}
		case "datastore":
			edges := []interface{}{map[string]interface{}{"node": map[string]interface{}{
				"id": "snap-other-volume", "volume": map[string]interface{}{"isDatastore": false},
			}}}
			for _, id := range api.datastore {
				edges = append(edges, map[string]interface{}{"node": map[string]interface{}{
					"id": id, "volume": map[string]interface{}{"isDatastore": true},
				}})
			}
			data = map[string]interface{}{"data": map[string]interface{}{"snapshotList": map[string]interface{}{"edges": edges}}}
		default:
			data = map[string]interface{}{"data": api.mutationRes}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))
	t.Cleanup(server.Close)
	return api, client.New(server.URL, "dummy-token", false, false)
}

func invoke(t *testing.T, a action.Action, values map[string]string) *action.InvokeResponse {
	t.Helper()
	ctx := context.Background()

	var schemaResp action.SchemaResponse
	a.Schema(ctx, action.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	raw := map[string]tftypes.Value{}
	for name, attrType := range objType.AttributeTypes {
		if value, ok := values[name]; ok {
			raw[name] = tftypes.NewValue(tftypes.String, value)
		} else {
			raw[name] = tftypes.NewValue(attrType, nil)
		}
	}

	req := action.InvokeRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, raw)}}
	resp := &action.InvokeResponse{}
	a.Invoke(ctx, req, resp)
	return resp
}

func TestVMPowerInvoke(t *testing.T) {
	tests := []struct {
		name        string
		mutationRes map[string]interface{}
		wantError   bool
		wantAwait   bool
	}{
		{
			name:        "sends the operation and awaits the task",
			mutationRes: map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"},
			wantAwait:   true,
		},
		{
			name:        "an unavailable operation fails without awaiting",
			mutationRes: map[string]interface{}{"__typename": "OperationUnavailable", "message": "vm is already off"},
			wantError:   true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api, ocpClient := newFakeAPI(t, nil, tc.mutationRes)
			resp := invoke(t, &vmPowerAction{client: ocpClient}, map[string]string{"vm_id": "vm-1", "operation": "SHUTDOWN"})

			require.Equal(t, tc.wantError, resp.Diagnostics.HasError(), resp.Diagnostics)
			power := api.callsOf("power")
			require.Len(t, power, 1)
			require.Equal(t, map[string]interface{}{"virtualHost": "vm-1", "operation": "SHUTDOWN"}, power[0].Variables["input"])
			require.Equal(t, tc.wantAwait, len(api.callsOf("")) > 0)
		})
	}
}

func TestVMPowerSchema_RejectsUnknownOperation(t *testing.T) {
	ctx := context.Background()
	var schemaResp action.SchemaResponse
	(&vmPowerAction{}).Schema(ctx, action.SchemaRequest{}, &schemaResp)
	operation := schemaResp.Schema.Attributes["operation"].(schema.StringAttribute)

	for value, wantError := range map[string]bool{"EMERGENCY_RESET": false, "HIBERNATE": true} {
		resp := validator.StringResponse{}
		for _, v := range operation.Validators {
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root("operation"), ConfigValue: types.StringValue(value)}, &resp)
		}
		require.Equal(t, wantError, resp.Diagnostics.HasError(), value)
	}
}

func TestVMRestoreInvoke(t *testing.T) {
	tests := []struct {
		name        string
		datastore   []string
		isolation   string
		wantInput   map[string]interface{}
		wantRestore bool
	}{
		{
			name:        "restores from the datastore snapshot of the group",
			datastore:   []string{"snap-ds"},
			isolation:   "FULL",
			wantInput:   map[string]interface{}{"virtualHost": "vm-1", "datastoreSnapshot": "snap-ds", "networkIsolation": "FULL"},
			wantRestore: true,
		},
		{
			name:        "network isolation is left out when unset",
			datastore:   []string{"snap-ds"},
			wantInput:   map[string]interface{}{"virtualHost": "vm-1", "datastoreSnapshot": "snap-ds"},
			wantRestore: true,
		},
		{name: "no datastore snapshot in the group", datastore: nil},
		{name: "several datastore snapshots in the group", datastore: []string{"snap-a", "snap-b"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api, ocpClient := newFakeAPI(t, tc.datastore, map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"})
			values := map[string]string{"vm_id": "vm-1", "snapshot_id": "grp-1"}
			if tc.isolation != "" {
				values["network_isolation"] = tc.isolation
			}
			resp := invoke(t, &vmRestoreAction{client: ocpClient}, values)

			datastoreCalls := api.callsOf("datastore")
			require.Len(t, datastoreCalls, 1)
			require.Equal(t, map[string]interface{}{"id": "grp-1"}, datastoreCalls[0].Variables)

			restores := api.callsOf("restore")
			if !tc.wantRestore {
				require.True(t, resp.Diagnostics.HasError())
				require.Empty(t, restores)
				return
			}
			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.Len(t, restores, 1)
			require.Equal(t, tc.wantInput, restores[0].Variables["input"])
			require.NotEmpty(t, api.callsOf(""), "the restore task must be awaited")
		})
	}
}

func TestVMRestoreInvoke_WaitingForApprovalIsAWarning(t *testing.T) {
	api, ocpClient := newFakeAPI(t, []string{"snap-ds"}, map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"})
	api.taskState = "AWAITING_ACTION"

	resp := invoke(t, &vmRestoreAction{client: ocpClient}, map[string]string{"vm_id": "vm-1", "snapshot_id": "grp-1"})

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Equal(t, 1, resp.Diagnostics.WarningsCount())
}

func restoreStatus(state string, taskState string) interface{} {
	return map[string]interface{}{"state": state, "taskExecutionList": map[string]interface{}{"edges": []interface{}{
		map[string]interface{}{"node": map[string]interface{}{"id": "task-old", "state": "SUCCESS", "createdAt": "2026-12-01T10:00:00+00:00"}},
		map[string]interface{}{"node": map[string]interface{}{"id": "task-1", "state": taskState, "createdAt": "2026-12-14T10:00:00+00:00"}},
	}}}
}

func TestVMRestoreDecisionInvoke(t *testing.T) {
	restorePollInterval = time.Millisecond
	t.Cleanup(func() { restorePollInterval = 15 * time.Second })

	tests := []struct {
		name        string
		mutationRes map[string]interface{}
		statuses    []interface{}
		wantError   bool
		wantPolls   int
	}{
		{
			name:        "sends the decision and waits until the restore is over",
			mutationRes: map[string]interface{}{"__typename": "SimpleResult", "ok": true},
			statuses:    []interface{}{restoreStatus("RESTORE_IN_PROGRESS", "RUNNING"), restoreStatus("RESTORE_IN_PROGRESS", "RUNNING"), restoreStatus("ACTIVE", "SUCCESS")},
			wantPolls:   3,
		},
		{
			name:        "a restore task that ended in failure is an error",
			mutationRes: map[string]interface{}{"__typename": "SimpleResult", "ok": true},
			statuses:    []interface{}{restoreStatus("RESTORE_IN_PROGRESS", "RUNNING"), restoreStatus("ACTIVE", "FAILURE")},
			wantError:   true,
			wantPolls:   2,
		},
		{
			name:        "a virtual machine that cannot be found is an error",
			mutationRes: map[string]interface{}{"__typename": "SimpleResult", "ok": true},
			statuses:    []interface{}{nil},
			wantError:   true,
			wantPolls:   1,
		},
		{
			name:        "a refused decision is an error and does not wait",
			mutationRes: map[string]interface{}{"__typename": "SimpleResult", "ok": false},
			statuses:    []interface{}{restoreStatus("ACTIVE", "SUCCESS")},
			wantError:   true,
			wantPolls:   0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api, ocpClient := newFakeAPI(t, nil, tc.mutationRes)
			api.statuses = tc.statuses
			resp := invoke(t, &vmRestoreDecisionAction{client: ocpClient}, map[string]string{"vm_id": "vm-1", "operation": "APPROVE"})

			require.Equal(t, tc.wantError, resp.Diagnostics.HasError(), resp.Diagnostics)
			decide := api.callsOf("decide")
			require.Len(t, decide, 1)
			require.Equal(t, map[string]interface{}{"virtualHost": "vm-1", "operation": "APPROVE"}, decide[0].Variables["input"])
			require.Len(t, api.callsOf("status"), tc.wantPolls)
		})
	}
}

func TestVMRestoreDecisionSchema_OnlyAllowsApproveAndCancel(t *testing.T) {
	ctx := context.Background()
	var schemaResp action.SchemaResponse
	(&vmRestoreDecisionAction{}).Schema(ctx, action.SchemaRequest{}, &schemaResp)
	validators := schemaResp.Schema.Attributes["operation"].(schema.StringAttribute).Validators

	for operation, wantError := range map[string]bool{"APPROVE": false, "CANCELED": false, "ABORT": true, "RESTART": true} {
		resp := &validator.StringResponse{}
		for _, v := range validators {
			v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(operation)}, resp)
		}
		require.Equal(t, wantError, resp.Diagnostics.HasError(), operation)
	}
}
