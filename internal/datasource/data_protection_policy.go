// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package datasource

import (
	"context"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &dppDataSource{}

func NewDataProtectionPolicyDataSource() datasource.DataSource {
	return &dppDataSource{}
}

type dppDataSource struct{ client *client.OCPClient }

func (d *dppDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_data_protection_policy"
}
func (d *dppDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, _ *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client.OCPClient)
}
func (d *dppDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Represents data protection configuration. Assignable to virtual machines and volumes;" +
			" describes frequency and retention of primary snapshots, secondary backup & archive.",
		Attributes: map[string]schema.Attribute{
			"id":          schema.StringAttribute{Optional: true, Computed: true},
			"customer_id": schema.StringAttribute{Optional: true, Computed: true},
			"note":        schema.StringAttribute{Optional: true, Computed: true},
			"is_immutable": schema.BoolAttribute{
				Description: "Primary & backup volume snapshot created with immutable data protection policy cannot" +
					" be deleted by _anyone_ before it's expiry time.",
				Optional: true,
				Computed: true,
			},
			"primary_snapshot_count": schema.Int32Attribute{Optional: true, Computed: true},
			"secondary_backup_count": schema.Int32Attribute{Optional: true, Computed: true},
			"archive_count":          schema.Int32Attribute{Optional: true, Computed: true},

			"datastore_suffix":                            schema.StringAttribute{Computed: true},
			"primary_snapshot_interval_minutes":           schema.Int32Attribute{Computed: true},
			"secondary_backup_interval_minutes":           schema.Int32Attribute{Computed: true},
			"archive_interval_minutes":                    schema.Int32Attribute{Computed: true},
			"geo_redundant_archive_count":                 schema.Int32Attribute{Computed: true},
			"geo_redundant_archive_interval_minutes":      schema.Int32Attribute{Computed: true},
			"custom_primary_snapshot_retention_days":      schema.Int32Attribute{Computed: true},
			"custom_secondary_backup_retention_days":      schema.Int32Attribute{Computed: true},
			"custom_archive_retention_days":               schema.Int32Attribute{Computed: true},
			"custom_geo_redundant_archive_retention_days": schema.Int32Attribute{Computed: true},
		},
	}
}

type dppDataSourceModel struct {
	ID                   types.String `tfsdk:"id"`
	CustomerID           types.String `tfsdk:"customer_id"`
	Note                 types.String `tfsdk:"note"`
	IsImmutable          types.Bool   `tfsdk:"is_immutable"`
	PrimarySnapshotCount types.Int32  `tfsdk:"primary_snapshot_count"`
	SecondaryBackupCount types.Int32  `tfsdk:"secondary_backup_count"`
	ArchiveCount         types.Int32  `tfsdk:"archive_count"`

	DatastoreSuffix                        types.String `tfsdk:"datastore_suffix"`
	PrimarySnapshotIntervalMinutes         types.Int32  `tfsdk:"primary_snapshot_interval_minutes"`
	SecondaryBackupIntervalMinutes         types.Int32  `tfsdk:"secondary_backup_interval_minutes"`
	ArchiveIntervalMinutes                 types.Int32  `tfsdk:"archive_interval_minutes"`
	GeoRedundantArchiveCount               types.Int32  `tfsdk:"geo_redundant_archive_count"`
	GeoRedundantArchiveIntervalMinutes     types.Int32  `tfsdk:"geo_redundant_archive_interval_minutes"`
	CustomPrimarySnapshotRetentionDays     types.Int32  `tfsdk:"custom_primary_snapshot_retention_days"`
	CustomSecondaryBackupRetentionDays     types.Int32  `tfsdk:"custom_secondary_backup_retention_days"`
	CustomArchiveRetentionDays             types.Int32  `tfsdk:"custom_archive_retention_days"`
	CustomGeoRedundantArchiveRetentionDays types.Int32  `tfsdk:"custom_geo_redundant_archive_retention_days"`
}

const dppQuery = `
query get($id: GlobalID, $filters: DataProtectionPolicyFilter, $required: Boolean! = true) {
  data: dataProtectionPolicy(id: $id, filters: $filters, required: $required) {
  	id
	customer { id } 
	note
	isImmutable
	primarySnapshotCount
	secondaryBackupCount
	archiveCount
	datastoreSuffix
	primarySnapshotIntervalMinutes
	secondaryBackupIntervalMinutes
	archiveIntervalMinutes
	geoRedundantArchiveCount
	geoRedundantArchiveIntervalMinutes
	customPrimarySnapshotRetentionDays
	customSecondaryBackupRetentionDays
	customArchiveRetentionDays
	customGeoRedundantArchiveRetentionDays
  }
}
`

func (d *dppDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data dppDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	filters := map[string]interface{}{}
	if utils.IsKnown(data.ID) {
		filters["id"] = map[string]string{"exact": data.ID.ValueString()}
	}
	if utils.IsKnown(data.CustomerID) {
		filters["customer"] = map[string]interface{}{"id": map[string]string{"exact": data.CustomerID.ValueString()}}
	}
	if utils.IsKnown(data.Note) {
		filters["note"] = map[string]string{"exact": data.Note.ValueString()}
	}
	if utils.IsKnown(data.IsImmutable) {
		filters["isImmutable"] = map[string]bool{"exact": data.IsImmutable.ValueBool()}
	}
	if utils.IsKnown(data.PrimarySnapshotCount) {
		filters["primarySnapshotCount"] = map[string]int32{"exact": data.PrimarySnapshotCount.ValueInt32()}
	}
	if utils.IsKnown(data.SecondaryBackupCount) {
		filters["secondaryBackupCount"] = map[string]int32{"exact": data.SecondaryBackupCount.ValueInt32()}
	}
	if utils.IsKnown(data.ArchiveCount) {
		filters["archiveCount"] = map[string]int32{"exact": data.ArchiveCount.ValueInt32()}
	}

	var result struct {
		Data struct {
			client.NodeGQL

			Note                 string         `json:"note"`
			Customer             client.NodeGQL `json:"customer"`
			IsImmutable          bool           `json:"isImmutable"`
			PrimarySnapshotCount int32          `json:"primarySnapshotCount"`
			SecondaryBackupCount int32          `json:"secondaryBackupCount"`
			ArchiveCount         int32          `json:"archiveCount"`

			DatastoreSuffix                        string `json:"datastoreSuffix"`
			PrimarySnapshotIntervalMinutes         int32  `json:"primarySnapshotIntervalMinutes"`
			SecondaryBackupIntervalMinutes         int32  `json:"secondaryBackupIntervalMinutes"`
			ArchiveIntervalMinutes                 int32  `json:"archiveIntervalMinutes"`
			GeoRedundantArchiveCount               int32  `json:"geoRedundantArchiveCount"`
			GeoRedundantArchiveIntervalMinutes     int32  `json:"geoRedundantArchiveIntervalMinutes"`
			CustomPrimarySnapshotRetentionDays     *int32 `json:"customPrimarySnapshotRetentionDays"`
			CustomSecondaryBackupRetentionDays     *int32 `json:"customSecondaryBackupRetentionDays"`
			CustomArchiveRetentionDays             *int32 `json:"customArchiveRetentionDays"`
			CustomGeoRedundantArchiveRetentionDays *int32 `json:"customGeoRedundantArchiveRetentionDays"`
		}
	}
	if err := d.client.Do(
		ctx,
		client.GQLRequest{Query: dppQuery, Variables: map[string]interface{}{"filters": filters}, Operation: "get"},
		&result,
		&client.DoOpts{Diags: &resp.Diagnostics},
	); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
		return
	}

	data.ID = types.StringValue(result.Data.ID)
	data.Note = types.StringValue(result.Data.Note)
	data.CustomerID = types.StringValue(result.Data.Customer.ID)
	data.IsImmutable = types.BoolValue(result.Data.IsImmutable)
	data.PrimarySnapshotCount = types.Int32Value(result.Data.PrimarySnapshotCount)
	data.SecondaryBackupCount = types.Int32Value(result.Data.SecondaryBackupCount)
	data.ArchiveCount = types.Int32Value(result.Data.ArchiveCount)
	data.DatastoreSuffix = types.StringValue(result.Data.DatastoreSuffix)
	data.PrimarySnapshotIntervalMinutes = types.Int32Value(result.Data.PrimarySnapshotIntervalMinutes)
	data.SecondaryBackupIntervalMinutes = types.Int32Value(result.Data.SecondaryBackupIntervalMinutes)
	data.ArchiveIntervalMinutes = types.Int32Value(result.Data.ArchiveIntervalMinutes)
	data.GeoRedundantArchiveCount = types.Int32Value(result.Data.GeoRedundantArchiveCount)
	data.GeoRedundantArchiveIntervalMinutes = types.Int32Value(result.Data.GeoRedundantArchiveIntervalMinutes)
	data.CustomPrimarySnapshotRetentionDays = types.Int32PointerValue(result.Data.CustomPrimarySnapshotRetentionDays)
	data.CustomSecondaryBackupRetentionDays = types.Int32PointerValue(result.Data.CustomSecondaryBackupRetentionDays)
	data.CustomArchiveRetentionDays = types.Int32PointerValue(result.Data.CustomArchiveRetentionDays)
	data.CustomGeoRedundantArchiveRetentionDays = types.Int32PointerValue(result.Data.CustomGeoRedundantArchiveRetentionDays)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
