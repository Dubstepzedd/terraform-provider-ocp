// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAwaitTask_StopsWhenTaskAwaitsAction(t *testing.T) {
	var polls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req GQLRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Query, "taskLogList") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"taskExecution": map[string]interface{}{}}})
			return
		}
		atomic.AddInt32(&polls, 1)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": map[string]interface{}{
				"taskExecution": map[string]interface{}{
					"id":    "task-1",
					"state": "AWAITING_ACTION",
					"step":  "TEST_CONNECTIVITY",
				},
			},
		})
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := New(server.URL, "token", true, false).AwaitTask(ctx, "task-1")

	require.Error(t, err)
	require.Contains(t, err.Error(), "task-1")
	require.Contains(t, err.Error(), "awaiting manual action")
	require.Contains(t, err.Error(), "TEST_CONNECTIVITY")
	require.NotContains(t, err.Error(), "timed out")
	require.Equal(t, int32(1), atomic.LoadInt32(&polls), "a task that cannot progress must not be polled again")
}
