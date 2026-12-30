package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestCanonicalPrefixValidator(t *testing.T) {
	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{"canonical", types.StringValue("fd00:1234:5678::/64"), false},
		{"null is left to the schema", types.StringNull(), false},
		{"unknown is left to the plan", types.StringUnknown(), false},
		{"upper case", types.StringValue("FD00:1234:5678::/64"), true},
		{"expanded zeros", types.StringValue("fd00:1234:5678:0:0:0:0:0/64"), true},
		{"host bits set", types.StringValue("fd00:1234:5678::1/64"), true},
		{"not a prefix", types.StringValue("fd00:1234:5678::"), true},
		{"garbage", types.StringValue("not a cidr"), true},
		{"shortest accepted", types.StringValue("fd00:1234:5678::/48"), false},
		{"longest accepted", types.StringValue("fd00:1234:5678::/120"), false},
		{"too large", types.StringValue("fd00:1234::/47"), true},
		{"too small", types.StringValue("fd00:1234:5678::/121"), true},
		{"ipv4", types.StringValue("100.64.0.0/10"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validator.StringRequest{Path: path.Root("network_range_v6"), ConfigValue: tt.value}
			resp := &validator.StringResponse{}

			canonicalPrefixValidator{}.ValidateString(context.Background(), req, resp)

			assert.Equal(t, tt.wantErr, resp.Diagnostics.HasError(), "diagnostics: %v", resp.Diagnostics)
		})
	}
}
