package provider

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	netbird "github.com/netbirdio/netbird/shared/management/client/rest"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &ReverseProxyToken{}
var _ resource.ResourceWithImportState = &ReverseProxyToken{}

func NewReverseProxyToken() resource.Resource {
	return &ReverseProxyToken{}
}

// ReverseProxyToken defines the resource implementation.
type ReverseProxyToken struct {
	client *netbird.Client
}

// ReverseProxyTokenModel describes the resource data model.
type ReverseProxyTokenModel struct {
	Id        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	ExpiresIn types.Int64  `tfsdk:"expires_in"`
	ExpiresAt types.String `tfsdk:"expires_at"`
	CreatedAt types.String `tfsdk:"created_at"`
	LastUsed  types.String `tfsdk:"last_used"`
	Token     types.String `tfsdk:"token"`
}

func (r *ReverseProxyToken) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_reverse_proxy_token"
}

func (r *ReverseProxyToken) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Create and revoke account-scoped reverse proxy access tokens",
		MarkdownDescription: `Create and revoke account-scoped reverse proxy access tokens. A self-hosted ` + "`netbird proxy`" + ` instance uses such a token to register with the management server.

The management API has no way to change a token, so every change replaces it, and destroying the resource revokes the token. A revoked token stays in the API's list with ` + "`revoked`" + ` set; this resource treats it as gone and plans a new one. Revoking a token disconnects every proxy that authenticated with it. ` + "`create_before_destroy`" + ` only orders the two steps within one apply: the old token is revoked in the same apply that creates the new one, so the proxies stay disconnected until the new token reaches them by a separate rollout.

An expired token stays in state, as with ` + "`netbird_token`" + `; Terraform plans no replacement when it expires, so rotate it before ` + "`expires_at`" + `, for example by changing ` + "`name`" + ` or with ` + "`replace_triggered_by`" + `.`,

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Token ID",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Token name, at most 255 characters",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"expires_in": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Token lifetime in seconds, at most 2147483647 (about 68 years). Leave unset for a token that never expires.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
				// The upper bound keeps the value within int on 32-bit builds, where
				// a larger value would wrap before it reaches the API, and far below
				// the point where the server's time.Duration overflows.
				Validators: []validator.Int64{int64validator.Between(1, math.MaxInt32)},
			},
			"expires_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Expiry timestamp, null for a token that never expires",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Creation timestamp",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"last_used": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Last usage time",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"token": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "Plaintext token. The API returns it only when the token is created, so it is unset after an import.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *ReverseProxyToken) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*netbird.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *netbird.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

// reverseProxyTokenAPIToTerraform maps a listed token onto the model. The token
// itself is not part of the listed object, so it is left as it is.
func reverseProxyTokenAPIToTerraform(token *api.ProxyToken, data *ReverseProxyTokenModel) {
	data.Id = types.StringValue(token.Id)
	data.Name = types.StringValue(token.Name)
	data.CreatedAt = types.StringValue(token.CreatedAt.Format(time.RFC3339))
	data.LastUsed = timeOrNull(token.LastUsed)
	data.ExpiresAt = timeOrNull(token.ExpiresAt)
	// After an import nothing but the two timestamps tells the lifetime, and the
	// server computes the expiry from the same instant it stores as the creation
	// time. Without this the first plan after an import replaces the token.
	if data.ExpiresIn.IsNull() && token.ExpiresAt != nil {
		if seconds := int64(math.Round(token.ExpiresAt.Sub(token.CreatedAt).Seconds())); seconds > 0 {
			data.ExpiresIn = types.Int64Value(seconds)
		}
	}
}

func timeOrNull(t *time.Time) types.String {
	if t == nil {
		return types.StringNull()
	}
	return types.StringValue(t.Format(time.RFC3339))
}

// findReverseProxyToken looks the token up by ID. The API lists tokens but has
// no endpoint for a single one, and it keeps revoked tokens in the list, so a
// revoked token counts as missing: it can no longer register a proxy.
func findReverseProxyToken(tokens []api.ProxyToken, id string) *api.ProxyToken {
	idx := slices.IndexFunc(tokens, func(t api.ProxyToken) bool { return t.Id == id })
	if idx < 0 || tokens[idx].Revoked {
		return nil
	}
	return &tokens[idx]
}

func (r *ReverseProxyToken) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ReverseProxyTokenModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	createRequest := api.ProxyTokenRequest{Name: data.Name.ValueString()}
	if !data.ExpiresIn.IsNull() {
		seconds := int(data.ExpiresIn.ValueInt64())
		createRequest.ExpiresIn = &seconds
	}

	created, err := r.client.ReverseProxyTokens.Create(ctx, createRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error creating ReverseProxyToken", err.Error())
		return
	}

	reverseProxyTokenAPIToTerraform(&api.ProxyToken{
		Id:        created.Id,
		Name:      created.Name,
		CreatedAt: created.CreatedAt,
		ExpiresAt: created.ExpiresAt,
		LastUsed:  created.LastUsed,
		Revoked:   created.Revoked,
	}, &data)
	data.Token = types.StringValue(created.PlainToken)

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ReverseProxyToken) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ReverseProxyTokenModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	tokens, err := r.client.ReverseProxyTokens.List(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error listing ReverseProxyTokens", err.Error())
		return
	}

	token := findReverseProxyToken(tokens, data.Id.ValueString())
	if token == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	reverseProxyTokenAPIToTerraform(token, &data)

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ReverseProxyToken) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Every configurable attribute requires replacement, so Terraform never
	// plans an update.
	resp.Diagnostics.AddError("Invalid Operation", "Reverse proxy tokens can't be updated")
}

func (r *ReverseProxyToken) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ReverseProxyTokenModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.ReverseProxyTokens.Delete(ctx, data.Id.ValueString())
	if err != nil && !netbird.IsNotFound(err) {
		resp.Diagnostics.AddError("Error revoking ReverseProxyToken", err.Error())
	}
}

func (r *ReverseProxyToken) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
