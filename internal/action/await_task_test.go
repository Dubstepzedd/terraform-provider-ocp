// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package action

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestAwaitTaskAction_ReportsTheTaskLogErrorsOfAFailedTask(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req client.GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Query, "taskLogList") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{
				"taskLogList": map[string]interface{}{"edges": []interface{}{
					map[string]interface{}{"node": map[string]interface{}{
						"createdAt": "2026-12-01T12:03:02+00:00", "severity": "ERROR", "log": "Connectivity test to `example-host` FAILED",
					}},
				}},
			}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{
			"id": "task-1", "state": "FAILURE", "step": "TEST_CONNECTIVITY",
		}}})
	}))
	defer server.Close()

	a := &awaitTaskAction{client: client.New(server.URL, "token", true, false)}

	var schemaResp action.SchemaResponse
	a.Schema(context.Background(), action.SchemaRequest{}, &schemaResp)
	config := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw: tftypes.NewValue(
			tftypes.Object{AttributeTypes: map[string]tftypes.Type{"task_id": tftypes.String}},
			map[string]tftypes.Value{"task_id": tftypes.NewValue(tftypes.String, "task-1")},
		),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp := &action.InvokeResponse{SendProgress: func(action.InvokeProgressEvent) {}}
	a.Invoke(ctx, action.InvokeRequest{Config: config}, resp)

	require.True(t, resp.Diagnostics.HasError())
	detail := resp.Diagnostics.Errors()[0].Detail()
	require.Contains(t, detail, "FAILURE")
	require.Contains(t, detail, "Connectivity test to `example-host` FAILED")
}
