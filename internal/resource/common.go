// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	defaultCreateTimeout = "20m"
	defaultReadTimeout   = "15s"
	defaultUpdateTimeout = "20m"
	defaultDeleteTimeout = "20m"
)

func defaultTimeoutsValue(create string, read string, update string, delete string) types.Object {
	return types.ObjectValueMust(map[string]attr.Type{
		"create": timetypes.GoDurationType{},
		"read":   timetypes.GoDurationType{},
		"update": timetypes.GoDurationType{},
		"delete": timetypes.GoDurationType{},
	}, map[string]attr.Value{
		"create": timetypes.NewGoDurationValueFromStringMust(create),
		"read":   timetypes.NewGoDurationValueFromStringMust(read),
		"update": timetypes.NewGoDurationValueFromStringMust(update),
		"delete": timetypes.NewGoDurationValueFromStringMust(delete),
	})
}

func timeoutAttribute(_ context.Context, create string, read string, update string, delete string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional: true,
		Computed: true,
		Default:  objectdefault.StaticValue(defaultTimeoutsValue(create, read, update, delete)),
		Attributes: map[string]schema.Attribute{
			"create": schema.StringAttribute{
				CustomType: timetypes.GoDurationType{},
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(create),
			},
			"read": schema.StringAttribute{
				CustomType: timetypes.GoDurationType{},
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(read),
			},
			"update": schema.StringAttribute{
				CustomType: timetypes.GoDurationType{},
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(update),
			},
			"delete": schema.StringAttribute{
				CustomType: timetypes.GoDurationType{},
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(delete),
			},
		},
	}
}

func replaceWhenElementCountChanges(_ context.Context, req planmodifier.ListRequest, resp *listplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = req.PlanValue.IsUnknown() || len(req.PlanValue.Elements()) != len(req.StateValue.Elements())
}

type timeoutsModel struct {
	Create timetypes.GoDuration `tfsdk:"create"`
	Read   timetypes.GoDuration `tfsdk:"read"`
	Update timetypes.GoDuration `tfsdk:"update"`
	Delete timetypes.GoDuration `tfsdk:"delete"`
}
