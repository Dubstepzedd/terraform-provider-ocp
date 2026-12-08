// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"testing"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestStaasVolumeFromGQL_IgnoresVisibilityThatIsNotAnNFSExport(t *testing.T) {
	data := &client.StaasVolumeGQL{
		Protocol: "ISCSI",
		Visibility: []struct {
			Typename string `json:"__typename"`
			ID       string
		}{{Typename: "iScsiVisibility"}},
	}

	vol := staasVolumeResourceModel{NfsExports: types.SetNull(nfsExportObjectType)}
	diags := vol.fromGQL(context.Background(), data)

	require.False(t, diags.HasError(), diags)
	require.True(t, vol.NfsExports.IsNull(), "an iSCSI volume must not gain an empty NFS export")
}
