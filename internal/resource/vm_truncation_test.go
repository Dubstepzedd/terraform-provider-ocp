// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestVMIntoModel_FailsOnlyWhenMoreItemsExistThanWereFetched(t *testing.T) {
	disks := func(returned, total int) string {
		nodes := make([]string, returned)
		for i := range nodes {
			nodes[i] = fmt.Sprintf(`{"node": {"id": "disk-%d", "key": %d, "sizeGB": 10}}`, i, i+1)
		}
		totalCount := ""
		if total >= 0 {
			totalCount = fmt.Sprintf(`"totalCount": %d, `, total)
		}
		return fmt.Sprintf(`{"id": "vh-1", "localDiskList": {%s"edges": [%s]}}`, totalCount, strings.Join(nodes, ","))
	}
	newVM := func() vmResourceModel {
		return vmResourceModel{NICS: emptyList(t, nicObjectType), Disks: emptyList(t, diskObjectType), Tags: types.SetNull(types.StringType)}
	}

	exact := newVM()
	require.False(t, exact.intoModel(context.Background(), mustVMGQL(t, disks(100, 100))).HasError(),
		"exactly one full page is not truncated when totalCount says so")

	more := newVM()
	diags := more.intoModel(context.Background(), mustVMGQL(t, disks(100, 150)))
	require.True(t, diags.HasError())
	require.Contains(t, diags.Errors()[0].Detail(), "localDiskList")
	require.Contains(t, diags.Errors()[0].Detail(), "100")

	unverifiable := newVM()
	require.True(t, unverifiable.intoModel(context.Background(), mustVMGQL(t, disks(10, -1))).HasError(),
		"a list without totalCount cannot be confirmed complete, however it is queried")
}
