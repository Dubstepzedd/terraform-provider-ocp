// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDoMutate_ReportsErrorTypenamesAsErrors(t *testing.T) {
	tests := []struct {
		name    string
		payload map[string]interface{}
		want    string
	}{
		{
			name:    "empty typename",
			payload: map[string]interface{}{},
			want:    "GQL response mutation's __typename is empty",
		},
		{
			name:    "Error",
			payload: map[string]interface{}{"__typename": "Error", "message": "something went wrong"},
			want:    "mutation failed with Error: something went wrong",
		},
		{
			name:    "OperationUnavailable",
			payload: map[string]interface{}{"__typename": "OperationUnavailable", "message": "Operation blocked."},
			want:    "mutation failed with OperationUnavailable: Operation blocked.",
		},
		{
			name:    "Unauthorized",
			payload: map[string]interface{}{"__typename": "Unauthorized", "message": "missing permission"},
			want:    "mutation failed with Unauthorized: missing permission",
		},
		{
			name: "ValidationErrors",
			payload: map[string]interface{}{
				"__typename": "ValidationErrors",
				"errors": []map[string]interface{}{
					{"field": "version", "messages": []string{"Only versions `V2` are allowed"}},
				},
			},
			want: "version: Only versions `V2` are allowed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"data": map[string]interface{}{"data": tc.payload},
				})
			}))
			defer server.Close()

			var res struct{ ID string }
			err := New(server.URL, "token", true, false).DoMutate(context.Background(), GQLRequest{Query: "mutation {}"}, &res)

			require.EqualError(t, err, tc.want)
		})
	}
}
