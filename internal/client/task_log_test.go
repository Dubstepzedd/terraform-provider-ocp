// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAwaitTask_IncludesLatestTaskLogErrorsInTheFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

		if strings.Contains(req.Query, "taskLogList") {
			node := func(at, severity, log string) map[string]interface{} {
				return map[string]interface{}{"node": map[string]interface{}{"createdAt": at, "severity": severity, "log": log}}
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{
				"taskLogList": map[string]interface{}{"edges": []interface{}{
					node("2026-12-01T12:00:00+00:00", "ERROR", "Oldest error"),
					node("2026-12-01T12:03:03+00:00", "INFO", "Server implementation failed."),
					node("2026-12-01T12:03:02+00:00", "ERROR", "Connectivity test to `tfgap-1` FAILED"),
					node("2026-12-01T12:03:04+00:00", "CRITICAL", "Newest critical"),
					node("2026-12-01T12:03:01+00:00", "ERROR", strings.Repeat("x", 1000)),
					node("2026-12-01T11:52:45+00:00", "DEBUG", "Restarting deployment."),
				}},
			}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{
			"id": "task-1", "state": "AWAITING_ACTION", "step": "TEST_CONNECTIVITY",
		}}})
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := New(server.URL, "token", true, false).AwaitTask(ctx, "task-1")

	require.Error(t, err)
	require.Contains(t, err.Error(), "awaiting manual action")
	require.Contains(t, err.Error(), "Connectivity test to `tfgap-1` FAILED")
	require.NotContains(t, err.Error(), strings.Repeat("x", 400), "a long log line must be cut")
	require.NotContains(t, err.Error(), "Server implementation failed.", "only ERROR and CRITICAL entries belong in the message")
	require.NotContains(t, err.Error(), "Oldest error", "only the newest three entries are kept")
	message := err.Error()
	require.Less(t, strings.Index(message, "Newest critical"), strings.Index(message, "Connectivity test"), "newest first")
	require.Less(t, strings.Index(message, "Connectivity test"), strings.Index(message, strings.Repeat("x", 300)), "newest first")
}
