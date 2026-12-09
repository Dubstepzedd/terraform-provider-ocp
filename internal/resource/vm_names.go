// Copyright @ Vivicta. All Rights Reserved. 2026
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"fmt"
	"strings"

	"github.com/Vivicta-SC/terraform-provider-ocp/internal/client"
	"github.com/Vivicta-SC/terraform-provider-ocp/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type nameLookup struct {
	kind   string
	id     string
	target path.Path
}

func lookupNames(ctx context.Context, c *client.OCPClient, lookups []nameLookup) ([]string, error) {
	variables := make(map[string]interface{}, len(lookups))
	declarations := make([]string, 0, len(lookups))
	fields := make([]string, 0, len(lookups))
	for i, lookup := range lookups {
		variable := fmt.Sprintf("id%d", i)
		variables[variable] = lookup.id
		declarations = append(declarations, fmt.Sprintf("$%s: GlobalID", variable))
		fields = append(fields, fmt.Sprintf("a%d: %s(id: $%s) { name }", i, lookup.kind, variable))
	}
	query := fmt.Sprintf("query get(%s) { %s }", strings.Join(declarations, ", "), strings.Join(fields, " "))

	var res map[string]struct{ Name string }
	if err := c.Do(ctx, client.GQLRequest{Query: query, Variables: variables, Operation: "get"}, &res); err != nil {
		return nil, err
	}
	names := make([]string, len(lookups))
	for i := range lookups {
		names[i] = res[fmt.Sprintf("a%d", i)].Name
	}
	return names, nil
}

func idChanged(planned types.String, prior types.String, hasPrior bool) bool {
	return utils.IsKnown(planned) && (!hasPrior || !planned.Equal(prior))
}

func resolvePlannedNames(ctx context.Context, c *client.OCPClient, state tfsdk.State, plan *tfsdk.Plan, diags *diag.Diagnostics) {
	hasPrior := !state.Raw.IsNull()

	var lookups []nameLookup
	for _, attribute := range []struct{ kind, id, name string }{
		{"customer", "customer_id", "customer_name"},
		{"domain", "domain_id", "domain_name"},
		{"project", "project_id", "project_name"},
		{"template", "template_id", "template_name"},
		{"tier", "tier_id", "tier_name"},
	} {
		var planned, prior types.String
		diags.Append(plan.GetAttribute(ctx, path.Root(attribute.id), &planned)...)
		if hasPrior {
			diags.Append(state.GetAttribute(ctx, path.Root(attribute.id), &prior)...)
		}
		if diags.HasError() {
			return
		}
		if idChanged(planned, prior, hasPrior) {
			lookups = append(lookups, nameLookup{attribute.kind, planned.ValueString(), path.Root(attribute.name)})
		}
	}

	var plannedNICs, priorNICs types.List
	diags.Append(plan.GetAttribute(ctx, path.Root("nics"), &plannedNICs)...)
	if hasPrior {
		diags.Append(state.GetAttribute(ctx, path.Root("nics"), &priorNICs)...)
	}
	if diags.HasError() {
		return
	}
	if utils.IsKnown(plannedNICs) {
		var plannedNIC, priorNIC []nicModel
		diags.Append(plannedNICs.ElementsAs(ctx, &plannedNIC, false)...)
		if hasPrior && utils.IsKnown(priorNICs) {
			diags.Append(priorNICs.ElementsAs(ctx, &priorNIC, false)...)
		}
		if diags.HasError() {
			return
		}
		for i, nic := range plannedNIC {
			var prior types.String
			if i < len(priorNIC) {
				prior = priorNIC[i].NetworkID
			}
			if idChanged(nic.NetworkID, prior, i < len(priorNIC)) {
				lookups = append(lookups, nameLookup{"network", nic.NetworkID.ValueString(), path.Root("nics").AtListIndex(i).AtName("network_name")})
			}
		}
	}

	if len(lookups) == 0 {
		return
	}

	names, err := lookupNames(ctx, c, lookups)
	if err != nil {
		diags.AddWarning("Could not resolve names for the plan", fmt.Sprintf("The names will be known after apply. %s", err))
		names = make([]string, len(lookups))
	}
	for i, lookup := range lookups {
		value := types.StringUnknown()
		if names[i] != "" {
			value = types.StringValue(names[i])
		}
		diags.Append(plan.SetAttribute(ctx, lookup.target, value)...)
	}
}
