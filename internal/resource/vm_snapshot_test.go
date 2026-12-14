// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

type snapshotCall struct {
	Operation string
	Variables map[string]interface{}
}

type snapshotAPI struct {
	mu        sync.Mutex
	calls     []snapshotCall
	group     interface{}
	datastore []string
}

func (a *snapshotAPI) operations() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ops := []string{}
	for _, call := range a.calls {
		ops = append(ops, call.Operation)
	}
	return ops
}

func (a *snapshotAPI) callsOf(operation string) []snapshotCall {
	a.mu.Lock()
	defer a.mu.Unlock()
	var calls []snapshotCall
	for _, call := range a.calls {
		if call.Operation == operation {
			calls = append(calls, call)
		}
	}
	return calls
}

func snapshotGroupJSON(vmIDs []string, snapshots ...map[string]interface{}) map[string]interface{} {
	vms := []interface{}{}
	for _, id := range vmIDs {
		vms = append(vms, map[string]interface{}{"node": map[string]interface{}{"id": id}})
	}
	nodes := []interface{}{}
	for _, snapshot := range snapshots {
		nodes = append(nodes, map[string]interface{}{"node": snapshot})
	}
	return map[string]interface{}{
		"id":              "grp-1",
		"virtualHostList": map[string]interface{}{"edges": vms},
		"snapshotList":    map[string]interface{}{"edges": nodes},
	}
}

func snapshotJSON(id string, expiresAt string) map[string]interface{} {
	return map[string]interface{}{
		"id": id, "note": "example note", "createdAt": "2026-01-01T00:00:00+00:00", "expiresAt": expiresAt,
	}
}

func newSnapshotAPI(t *testing.T, group interface{}, datastore ...string) (*snapshotAPI, *client.OCPClient) {
	t.Helper()
	api := &snapshotAPI{group: group, datastore: datastore}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gqlReq client.GQLRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gqlReq))

		var data interface{}
		switch gqlReq.Operation {
		case "":
			data = map[string]interface{}{"taskExecution": map[string]interface{}{"id": "task-1", "state": "SUCCESS"}}
		case "get":
			data = map[string]interface{}{"data": api.group}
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
		case "create":
			data = map[string]interface{}{"data": map[string]interface{}{
				"__typename":    "SnapshotConsistentCreateResult",
				"taskExecution": map[string]interface{}{"id": "task-1"},
				"snapshotGroup": map[string]interface{}{"id": "grp-1"},
			}}
		case "updateRetention":
			data = map[string]interface{}{"data": map[string]interface{}{
				"__typename": "SnapshotNode", "id": gqlReq.Variables["snapshot"],
			}}
		case "delete":
			data = map[string]interface{}{"data": map[string]interface{}{"__typename": "TaskExecutionNode", "id": "task-1"}}
		default:
			http.Error(w, "unexpected operation "+gqlReq.Operation, http.StatusBadRequest)
			return
		}

		api.mu.Lock()
		api.calls = append(api.calls, snapshotCall{Operation: gqlReq.Operation, Variables: gqlReq.Variables})
		api.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))
	t.Cleanup(server.Close)
	return api, client.New(server.URL, "dummy-token", false, false)
}

func snapshotTimeouts() timeoutsModel {
	return timeoutsModel{
		Create: timetypes.NewGoDurationValue(time.Minute),
		Read:   timetypes.NewGoDurationValue(time.Minute),
		Update: timetypes.NewGoDurationValue(time.Minute),
		Delete: timetypes.NewGoDurationValue(time.Minute),
	}
}

func snapshotSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	var schemaResp resource.SchemaResponse
	(&vmSnapshotResource{}).Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	require.False(t, schemaResp.Diagnostics.HasError(), schemaResp.Diagnostics)
	return schemaResp
}

func snapshotModel(retention types.Int32) vmSnapshotResourceModel {
	return vmSnapshotResourceModel{
		ID:                  types.StringValue("grp-1"),
		VMID:                types.StringValue("vm-1"),
		Note:                types.StringValue("example note"),
		Retention:           retention,
		ReplicateToBackup:   types.BoolNull(),
		ReplicateToArchive:  types.BoolNull(),
		RetentionOnBackup:   types.Int32Null(),
		RetentionOnArchive:  types.Int32Null(),
		IsImmutable:         types.BoolNull(),
		SnapshotIDs:         types.SetValueMust(types.StringType, nil),
		DatastoreSnapshotID: types.StringValue("snap-1"),
		ExpiresAt:           types.StringValue("2026-01-08T00:00:00+00:00"),
		Timeouts:            snapshotTimeouts(),
	}
}

func TestVMSnapshotCreate_SendsInputAndFillsComputed(t *testing.T) {
	group := snapshotGroupJSON(
		[]string{"vm-1"},
		snapshotJSON("snap-1", "2026-01-15T00:00:00+00:00"),
		snapshotJSON("snap-2", "2026-01-11T00:00:00+00:00"),
	)

	tests := []struct {
		name          string
		mutate        func(*vmSnapshotResourceModel)
		datastore     []string
		wantInput     map[string]interface{}
		wantRetention int32
		wantDatastore types.String
	}{
		{
			name: "every option is sent",
			mutate: func(m *vmSnapshotResourceModel) {
				m.ReplicateToBackup = types.BoolValue(true)
				m.ReplicateToArchive = types.BoolValue(false)
				m.RetentionOnBackup = types.Int32Value(30)
				m.RetentionOnArchive = types.Int32Value(90)
				m.IsImmutable = types.BoolValue(true)
			},
			wantInput: map[string]interface{}{
				"virtualHost": "vm-1", "note": "example note", "retention": float64(7),
				"replicateToBackup": true, "replicateToArchive": false,
				"retentionOnBackup": float64(30), "retentionOnArchive": float64(90), "isImmutable": true,
			},
			datastore:     []string{"snap-2"},
			wantRetention: 7,
			wantDatastore: types.StringValue("snap-2"),
		},
		{
			name: "unset options are left out and retention is derived",
			mutate: func(m *vmSnapshotResourceModel) {
				m.Retention = types.Int32Unknown()
			},
			datastore:     []string{"snap-2"},
			wantInput:     map[string]interface{}{"virtualHost": "vm-1", "note": "example note"},
			wantRetention: 10,
			wantDatastore: types.StringValue("snap-2"),
		},
		{
			name:          "datastore snapshot stays null unless exactly one matches",
			mutate:        func(m *vmSnapshotResourceModel) {},
			datastore:     []string{"snap-1", "snap-2"},
			wantInput:     map[string]interface{}{"virtualHost": "vm-1", "note": "example note", "retention": float64(7)},
			wantRetention: 7,
			wantDatastore: types.StringNull(),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api, ocpClient := newSnapshotAPI(t, group, tc.datastore...)
			r := &vmSnapshotResource{client: ocpClient}
			ctx := context.Background()
			schemaResp := snapshotSchema(t)

			model := snapshotModel(types.Int32Value(7))
			model.ID = types.StringUnknown()
			model.SnapshotIDs = types.SetUnknown(types.StringType)
			model.DatastoreSnapshotID = types.StringUnknown()
			model.ExpiresAt = types.StringUnknown()
			tc.mutate(&model)

			req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: schemaResp.Schema}}
			require.False(t, req.Plan.Set(ctx, &model).HasError())
			resp := &resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			r.Create(ctx, req, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			calls := api.callsOf("create")
			require.Len(t, calls, 1)
			require.Equal(t, tc.wantInput, calls[0].Variables["input"])

			var got vmSnapshotResourceModel
			require.False(t, resp.State.Get(ctx, &got).HasError())
			require.Equal(t, "grp-1", got.ID.ValueString())
			require.Equal(t, tc.wantDatastore, got.DatastoreSnapshotID)
			require.Equal(t, "2026-01-11T00:00:00+00:00", got.ExpiresAt.ValueString())
			require.Equal(t, tc.wantRetention, got.Retention.ValueInt32())
			var ids []string
			require.False(t, got.SnapshotIDs.ElementsAs(ctx, &ids, false).HasError())
			require.ElementsMatch(t, []string{"snap-1", "snap-2"}, ids)
		})
	}
}

func TestVMSnapshotUpdate_RetentionIsUpdatedOnEverySnapshotInPlace(t *testing.T) {
	group := snapshotGroupJSON(
		[]string{"vm-1"},
		snapshotJSON("snap-1", "2026-01-15T00:00:00+00:00"),
		snapshotJSON("snap-2", "2026-01-15T00:00:00+00:00"),
	)
	api, ocpClient := newSnapshotAPI(t, group, "snap-1")
	r := &vmSnapshotResource{client: ocpClient}
	ctx := context.Background()
	schemaResp := snapshotSchema(t)

	state := snapshotModel(types.Int32Value(7))
	plan := snapshotModel(types.Int32Value(14))
	plan.ExpiresAt = types.StringUnknown()

	req := resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: schemaResp.Schema},
		State: tfsdk.State{Schema: schemaResp.Schema},
	}
	require.False(t, req.Plan.Set(ctx, &plan).HasError())
	require.False(t, req.State.Set(ctx, &state).HasError())
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: req.State.Raw}}
	r.Update(ctx, req, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	updates := api.callsOf("updateRetention")
	require.Len(t, updates, 2)
	require.ElementsMatch(t,
		[]interface{}{"snap-1", "snap-2"},
		[]interface{}{updates[0].Variables["snapshot"], updates[1].Variables["snapshot"]},
	)
	for _, update := range updates {
		require.Equal(t, float64(14), update.Variables["retention"])
	}
	require.NotContains(t, api.operations(), "create")
	require.NotContains(t, api.operations(), "delete")

	var got vmSnapshotResourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, int32(14), got.Retention.ValueInt32())
	require.Equal(t, "2026-01-15T00:00:00+00:00", got.ExpiresAt.ValueString())
}

func TestVMSnapshotRead_RemovesResourceWhenSnapshotsAreGone(t *testing.T) {
	tests := []struct {
		name  string
		group interface{}
	}{
		{"group does not exist", nil},
		{"all snapshots expired", snapshotGroupJSON([]string{"vm-1"})},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, ocpClient := newSnapshotAPI(t, tc.group)
			r := &vmSnapshotResource{client: ocpClient}
			ctx := context.Background()
			schemaResp := snapshotSchema(t)

			state := snapshotModel(types.Int32Value(7))
			req := resource.ReadRequest{State: tfsdk.State{Schema: schemaResp.Schema}}
			require.False(t, req.State.Set(ctx, &state).HasError())
			resp := &resource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: req.State.Raw}}
			r.Read(ctx, req, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.True(t, resp.State.Raw.IsNull(), "resource must be removed from the state")
		})
	}
}

func TestVMSnapshotImport_ReadFillsVMAndNoteFromGroup(t *testing.T) {
	group := snapshotGroupJSON([]string{"vm-1"}, snapshotJSON("snap-1", "2026-01-15T00:00:00+00:00"))
	_, ocpClient := newSnapshotAPI(t, group, "snap-1")
	r := &vmSnapshotResource{client: ocpClient}
	ctx := context.Background()
	schemaResp := snapshotSchema(t)

	importResp := &resource.ImportStateResponse{State: tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "grp-1"}, importResp)
	require.False(t, importResp.Diagnostics.HasError(), importResp.Diagnostics)

	resp := &resource.ReadResponse{State: importResp.State}
	r.Read(ctx, resource.ReadRequest{State: importResp.State}, resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)

	var vmID, note, datastore types.String
	require.False(t, resp.State.GetAttribute(ctx, path.Root("vm_id"), &vmID).HasError())
	require.False(t, resp.State.GetAttribute(ctx, path.Root("note"), &note).HasError())
	require.False(t, resp.State.GetAttribute(ctx, path.Root("datastore_snapshot_id"), &datastore).HasError())
	require.Equal(t, "vm-1", vmID.ValueString())
	require.Equal(t, "example note", note.ValueString())
	require.Equal(t, "snap-1", datastore.ValueString())
}

func TestVMSnapshotDelete_SendsEverySnapshotOfTheGroup(t *testing.T) {
	tests := []struct {
		name       string
		group      interface{}
		wantDelete bool
	}{
		{
			name: "group still has snapshots",
			group: snapshotGroupJSON(
				[]string{"vm-1"},
				snapshotJSON("snap-1", "2026-01-15T00:00:00+00:00"),
				snapshotJSON("snap-2", "2026-01-15T00:00:00+00:00"),
			),
			wantDelete: true,
		},
		{name: "already gone", group: nil, wantDelete: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api, ocpClient := newSnapshotAPI(t, tc.group)
			r := &vmSnapshotResource{client: ocpClient}
			ctx := context.Background()
			schemaResp := snapshotSchema(t)

			state := snapshotModel(types.Int32Value(7))
			req := resource.DeleteRequest{State: tfsdk.State{Schema: schemaResp.Schema}}
			require.False(t, req.State.Set(ctx, &state).HasError())
			resp := &resource.DeleteResponse{State: req.State}
			r.Delete(ctx, req, resp)

			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			deletes := api.callsOf("delete")
			if !tc.wantDelete {
				require.Empty(t, deletes)
				return
			}
			require.Len(t, deletes, 1)
			require.ElementsMatch(t, []interface{}{"snap-1", "snap-2"}, deletes[0].Variables["snapshots"])
		})
	}
}
