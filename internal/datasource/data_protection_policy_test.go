// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestDataProtectionPolicyDataSource_ReturnsWhatTheAPIReports(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": map[string]interface{}{"data": map[string]interface{}{
			"id":                   "dpp-1",
			"customer":             map[string]interface{}{"id": "cust-1"},
			"note":                 "2 days primary | 7 days backup",
			"isImmutable":          true,
			"primarySnapshotCount": 96,
			"secondaryBackupCount": 14,
			"archiveCount":         0,

			"datastoreSuffix":                        "example",
			"primarySnapshotIntervalMinutes":         30,
			"secondaryBackupIntervalMinutes":         1440,
			"archiveIntervalMinutes":                 10080,
			"geoRedundantArchiveCount":               3,
			"geoRedundantArchiveIntervalMinutes":     43200,
			"customPrimarySnapshotRetentionDays":     5,
			"customSecondaryBackupRetentionDays":     14,
			"customArchiveRetentionDays":             90,
			"customGeoRedundantArchiveRetentionDays": 365,
		}}})
	}))
	defer server.Close()

	ctx := context.Background()
	d := &dppDataSource{client: client.New(server.URL, "token", true, false)}

	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx)
	null := func(t tftypes.Type) tftypes.Value { return tftypes.NewValue(t, nil) }

	cfg := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw: tftypes.NewValue(objType, map[string]tftypes.Value{
			"id":                     null(tftypes.String),
			"customer_id":            tftypes.NewValue(tftypes.String, "cust-1"),
			"note":                   null(tftypes.String),
			"is_immutable":           null(tftypes.Bool),
			"primary_snapshot_count": tftypes.NewValue(tftypes.Number, 96),
			"secondary_backup_count": null(tftypes.Number),
			"archive_count":          null(tftypes.Number),

			"datastore_suffix":                            null(tftypes.String),
			"primary_snapshot_interval_minutes":           null(tftypes.Number),
			"secondary_backup_interval_minutes":           null(tftypes.Number),
			"archive_interval_minutes":                    null(tftypes.Number),
			"geo_redundant_archive_count":                 null(tftypes.Number),
			"geo_redundant_archive_interval_minutes":      null(tftypes.Number),
			"custom_primary_snapshot_retention_days":      null(tftypes.Number),
			"custom_secondary_backup_retention_days":      null(tftypes.Number),
			"custom_archive_retention_days":               null(tftypes.Number),
			"custom_geo_redundant_archive_retention_days": null(tftypes.Number),
		}),
	}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}
	d.Read(ctx, datasource.ReadRequest{Config: cfg}, resp)

	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	var got dppDataSourceModel
	require.False(t, resp.State.Get(ctx, &got).HasError())
	require.Equal(t, "2 days primary | 7 days backup", got.Note.ValueString())
	require.True(t, got.IsImmutable.ValueBool())
	require.Equal(t, int32(96), got.PrimarySnapshotCount.ValueInt32())
	require.Equal(t, int32(14), got.SecondaryBackupCount.ValueInt32())
	require.Equal(t, int32(0), got.ArchiveCount.ValueInt32())
	require.Equal(t, "example", got.DatastoreSuffix.ValueString())
	require.Equal(t, int32(30), got.PrimarySnapshotIntervalMinutes.ValueInt32())
	require.Equal(t, int32(1440), got.SecondaryBackupIntervalMinutes.ValueInt32())
	require.Equal(t, int32(10080), got.ArchiveIntervalMinutes.ValueInt32())
	require.Equal(t, int32(3), got.GeoRedundantArchiveCount.ValueInt32())
	require.Equal(t, int32(43200), got.GeoRedundantArchiveIntervalMinutes.ValueInt32())
	require.Equal(t, int32(5), got.CustomPrimarySnapshotRetentionDays.ValueInt32())
	require.Equal(t, int32(14), got.CustomSecondaryBackupRetentionDays.ValueInt32())
	require.Equal(t, int32(90), got.CustomArchiveRetentionDays.ValueInt32())
	require.Equal(t, int32(365), got.CustomGeoRedundantArchiveRetentionDays.ValueInt32())
}
