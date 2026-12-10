package provider

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// canonicalPrefixValidator requires a CIDR in the form the management server returns it:
// lower case, compressed, with no host bits set. The server stores the parsed prefix, so
// any other spelling of the same range would come back different from the planned value
// and fail Terraform's consistency check after apply.
type canonicalPrefixValidator struct{}

var _ validator.String = canonicalPrefixValidator{}

func (canonicalPrefixValidator) Description(context.Context) string {
	return "value must be a CIDR in canonical form, lower case with no host bits set"
}

func (v canonicalPrefixValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (canonicalPrefixValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueString()
	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid CIDR", fmt.Sprintf("%q is not a valid CIDR: %v", value, err))
		return
	}

	if canonical := prefix.Masked().String(); canonical != value {
		resp.Diagnostics.AddAttributeError(req.Path, "CIDR is not in canonical form",
			fmt.Sprintf("Use %q instead of %q. The management server returns the canonical form, so any other spelling of the range would show as a change after apply.", canonical, value))
	}
}
