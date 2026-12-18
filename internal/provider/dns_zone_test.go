package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

func Test_dnsZoneAPIToTerraform(t *testing.T) {
	cases := []struct {
		resource *api.Zone
		expected DNSZoneModel
	}{
		{
			resource: &api.Zone{
				Id:                 "zone123",
				Name:               "Test Zone",
				Domain:             "example.com",
				Enabled:            true,
				EnableSearchDomain: false,
				DistributionGroups: []string{},
			},
			expected: DNSZoneModel{
				Id:                 types.StringValue("zone123"),
				Name:               types.StringValue("Test Zone"),
				Domain:             types.StringValue("example.com"),
				Enabled:            types.BoolValue(true),
				EnableSearchDomain: types.BoolValue(false),
				DistributionGroups: types.SetValueMust(types.StringType, []attr.Value{}),
			},
		},
		{
			resource: &api.Zone{
				Id:                 "zone456",
				Name:               "Internal Zone",
				Domain:             "internal.local",
				Enabled:            false,
				EnableSearchDomain: true,
				DistributionGroups: []string{"grp1", "grp2"},
			},
			expected: DNSZoneModel{
				Id:                 types.StringValue("zone456"),
				Name:               types.StringValue("Internal Zone"),
				Domain:             types.StringValue("internal.local"),
				Enabled:            types.BoolValue(false),
				EnableSearchDomain: types.BoolValue(true),
				DistributionGroups: types.SetValueMust(types.StringType, []attr.Value{
					types.StringValue("grp1"),
					types.StringValue("grp2"),
				}),
			},
		},
	}

	for _, c := range cases {
		var out DNSZoneModel
		outDiag := dnsZoneAPIToTerraform(context.Background(), c.resource, &out)
		if outDiag.HasError() {
			t.Fatalf("Expected no error diagnostics, found %d errors", outDiag.ErrorsCount())
		}

		if !reflect.DeepEqual(out, c.expected) {
			t.Fatalf("Expected:\n%#v\nFound:\n%#v", c.expected, out)
		}
	}
}

// Test_DNSZone_ReplaceOnChange pins which attributes force a new zone. The server
// rejects a changed domain with "zone domain cannot be updated", so a plan that
// updates it in place can never apply. Every other attribute is updatable and
// must not be replaced.
func Test_DNSZone_ReplaceOnChange(t *testing.T) {
	var resp resource.SchemaResponse
	NewDNSZone().Schema(context.Background(), resource.SchemaRequest{}, &resp)

	// Only null-ness of the raw state and plan is read by RequiresReplace.
	state := tfsdk.State{Raw: rawKnown()}
	plan := tfsdk.Plan{Raw: rawKnown()}
	groups := func(ids ...string) types.Set {
		vals := make([]attr.Value, len(ids))
		for i, id := range ids {
			vals[i] = types.StringValue(id)
		}
		return types.SetValueMust(types.StringType, vals)
	}

	cases := []struct {
		attribute   string
		wantReplace bool
		replaces    func(a schema.Attribute) bool
	}{
		{attribute: "domain", wantReplace: true, replaces: func(a schema.Attribute) bool {
			return stringReplaces(t, a, types.StringValue("old.example.app"), types.StringValue("new.example.app"), state, plan)
		}},
		{attribute: "name", replaces: func(a schema.Attribute) bool {
			return stringReplaces(t, a, types.StringValue("old"), types.StringValue("new"), state, plan)
		}},
		{attribute: "enabled", replaces: func(a schema.Attribute) bool {
			for _, m := range attrAs[schema.BoolAttribute](t, a).PlanModifiers {
				r := &planmodifier.BoolResponse{PlanValue: types.BoolValue(false)}
				m.PlanModifyBool(context.Background(), planmodifier.BoolRequest{
					State: state, Plan: plan, StateValue: types.BoolValue(true), PlanValue: types.BoolValue(false),
				}, r)
				if r.RequiresReplace {
					return true
				}
			}
			return false
		}},
		{attribute: "enable_search_domain", replaces: func(a schema.Attribute) bool {
			for _, m := range attrAs[schema.BoolAttribute](t, a).PlanModifiers {
				r := &planmodifier.BoolResponse{PlanValue: types.BoolValue(true)}
				m.PlanModifyBool(context.Background(), planmodifier.BoolRequest{
					State: state, Plan: plan, StateValue: types.BoolValue(false), PlanValue: types.BoolValue(true),
				}, r)
				if r.RequiresReplace {
					return true
				}
			}
			return false
		}},
		{attribute: "distribution_groups", replaces: func(a schema.Attribute) bool {
			for _, m := range attrAs[schema.SetAttribute](t, a).PlanModifiers {
				r := &planmodifier.SetResponse{PlanValue: groups("g2")}
				m.PlanModifySet(context.Background(), planmodifier.SetRequest{
					State: state, Plan: plan, StateValue: groups("g1"), PlanValue: groups("g2"),
				}, r)
				if r.RequiresReplace {
					return true
				}
			}
			return false
		}},
	}

	for _, c := range cases {
		t.Run(c.attribute, func(t *testing.T) {
			a, ok := resp.Schema.Attributes[c.attribute]
			if !ok {
				t.Fatalf("attribute %q is not in the schema", c.attribute)
			}
			if got := c.replaces(a); got != c.wantReplace {
				t.Errorf("changing %s requires replace = %v, want %v", c.attribute, got, c.wantReplace)
			}
		})
	}
}

func stringReplaces(t *testing.T, a schema.Attribute, from, to types.String, state tfsdk.State, plan tfsdk.Plan) bool {
	t.Helper()
	for _, m := range attrAs[schema.StringAttribute](t, a).PlanModifiers {
		r := &planmodifier.StringResponse{PlanValue: to}
		m.PlanModifyString(context.Background(), planmodifier.StringRequest{
			State: state, Plan: plan, StateValue: from, PlanValue: to,
		}, r)
		if r.RequiresReplace {
			return true
		}
	}
	return false
}

// attrAs asserts the attribute's concrete schema type, failing the test with a
// message rather than panicking when the schema type changes.
func attrAs[T schema.Attribute](t *testing.T, a schema.Attribute) T {
	t.Helper()
	v, ok := a.(T)
	if !ok {
		t.Fatalf("attribute is %T, want %T", a, v)
	}
	return v
}
