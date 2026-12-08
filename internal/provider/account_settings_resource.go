// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	netbird "github.com/netbirdio/netbird/shared/management/client/rest"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &AccountSettings{}
var _ resource.ResourceWithImportState = &AccountSettings{}

// pqMlkemModeDescription is shared by the resource and the data source.
const pqMlkemModeDescription = "(Experimental) Minimum ML-KEM post-quantum mode for peers that support it: `off`, `permissive` or `strict`. " +
	"A peer runs the stricter of this mode and its local setting, so `off` never turns ML-KEM off on a peer. " +
	"`strict` blocks traffic to a peer until the ML-KEM key is established; embedded proxy peers run at most `permissive`. " +
	"`permissive` and `strict` require NetBird 0.85.0 or later."

func NewAccountSettings() resource.Resource {
	return &AccountSettings{}
}

// AccountSettings defines the resource implementation.
type AccountSettings struct {
	client *netbird.Client
}

// AccountSettingsModel describes the resource data model.
type AccountSettingsModel struct {
	Id                                 types.String `tfsdk:"id"`
	JwtAllowGroups                     types.List   `tfsdk:"jwt_allow_groups"`
	JwtGroupsClaimName                 types.String `tfsdk:"jwt_groups_claim_name"`
	PeerLoginExpiration                types.Int32  `tfsdk:"peer_login_expiration"`
	PeerInactivityExpiration           types.Int32  `tfsdk:"peer_inactivity_expiration"`
	PeerLoginExpirationEnabled         types.Bool   `tfsdk:"peer_login_expiration_enabled"`
	PeerInactivityExpirationEnabled    types.Bool   `tfsdk:"peer_inactivity_expiration_enabled"`
	RegularUsersViewBlocked            types.Bool   `tfsdk:"regular_users_view_blocked"`
	GroupsPropagationEnabled           types.Bool   `tfsdk:"groups_propagation_enabled"`
	JwtGroupsEnabled                   types.Bool   `tfsdk:"jwt_groups_enabled"`
	RoutingPeerDnsResolutionEnabled    types.Bool   `tfsdk:"routing_peer_dns_resolution_enabled"`
	PeerApprovalEnabled                types.Bool   `tfsdk:"peer_approval_enabled"`
	NetworkTrafficLogsEnabled          types.Bool   `tfsdk:"network_traffic_logs_enabled"`
	NetworkTrafficPacketCounterEnabled types.Bool   `tfsdk:"network_traffic_packet_counter_enabled"`
	AutoUpdateVersion                  types.String `tfsdk:"auto_update_version"`
	DnsDomain                          types.String `tfsdk:"dns_domain"`
	NetworkRange                       types.String `tfsdk:"network_range"`
	LazyConnectionEnabled              types.Bool   `tfsdk:"lazy_connection_enabled"`
	UserApprovalRequired               types.Bool   `tfsdk:"user_approval_required"`
	NetworkTrafficLogsGroups           types.List   `tfsdk:"network_traffic_logs_groups"`
	PeerExposeEnabled                  types.Bool   `tfsdk:"peer_expose_enabled"`
	PeerExposeGroups                   types.List   `tfsdk:"peer_expose_groups"`
	PqMlkemMode                        types.String `tfsdk:"pq_mlkem_mode"`
}

func (r *AccountSettings) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_account_settings"
}

func (r *AccountSettings) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Account-wide Settings",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The unique identifier of an account",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"jwt_allow_groups": schema.ListAttribute{
				MarkdownDescription: "List of groups to which users are allowed access",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"jwt_groups_claim_name": schema.StringAttribute{
				MarkdownDescription: "Name of the claim from which we extract groups names to add it to account groups.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"peer_login_expiration": schema.Int32Attribute{
				MarkdownDescription: "Period of time after which peer login expires (seconds).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int32{int32planmodifier.UseStateForUnknown()},
				// https://github.com/netbirdio/netbird/blob/main/management/server/account.go#L281
				Validators: []validator.Int32{int32validator.Between(3600, 180*24*3600)},
			},
			"peer_inactivity_expiration": schema.Int32Attribute{
				MarkdownDescription: "Period of time of inactivity after which peer session expires (seconds).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Int32{int32planmodifier.UseStateForUnknown()},
			},
			"peer_login_expiration_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables peer login expiration globally. After peer's login has expired the user has to log in (authenticate). Applies only to peers that were added by a user (interactive SSO login).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"peer_inactivity_expiration_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables peer inactivity expiration globally. After peer's session has expired the user has to log in (authenticate). Applies only to peers that were added by a user (interactive SSO login).",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"regular_users_view_blocked": schema.BoolAttribute{
				MarkdownDescription: "Allows blocking regular users from viewing parts of the system.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"groups_propagation_enabled": schema.BoolAttribute{
				MarkdownDescription: "Allows propagate the new user auto groups to peers that belongs to the user",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"jwt_groups_enabled": schema.BoolAttribute{
				MarkdownDescription: "Allows extract groups from JWT claim and add it to account groups.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"routing_peer_dns_resolution_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables DNS resolution on the routing peers",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"peer_approval_enabled": schema.BoolAttribute{
				MarkdownDescription: "(Cloud only) Enables or disables peer approval globally. If enabled, all peers added will be in pending state until approved by an admin.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"network_traffic_logs_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables network traffic logging. If enabled, all network traffic events from peers will be stored.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"network_traffic_packet_counter_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables network traffic packet counter. If enabled, network packets and their size will be counted and reported. (This can have an slight impact on performance)",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"auto_update_version": schema.StringAttribute{
				MarkdownDescription: "Set Clients auto-update version. \"latest\", \"disabled\", or a specific version (e.g \"0.64.5\")",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dns_domain": schema.StringAttribute{
				MarkdownDescription: "Allows to define a custom DNS domain for the account",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"network_range": schema.StringAttribute{
				MarkdownDescription: "Allows to define a custom network range for the account in CIDR format",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"lazy_connection_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables experimental lazy connection",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"user_approval_required": schema.BoolAttribute{
				MarkdownDescription: "Enables manual approval for new users joining via domain matching. When enabled, users are blocked with pending approval status until explicitly approved by an admin.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"network_traffic_logs_groups": schema.ListAttribute{
				MarkdownDescription: "Limits traffic logging to these groups. If unset all peers are enabled.",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"peer_expose_enabled": schema.BoolAttribute{
				MarkdownDescription: "Enables or disables peer expose. If enabled, peers can expose local services through the reverse proxy using the CLI.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"peer_expose_groups": schema.ListAttribute{
				MarkdownDescription: "Limits which peer groups are allowed to expose services. If empty, all peers are allowed when peer expose is enabled.",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			// No UseStateForUnknown: it would put the mode from state in the plan,
			// and the apply would undo a change made on the server since then.
			"pq_mlkem_mode": schema.StringAttribute{
				MarkdownDescription: pqMlkemModeDescription + " If unset, the account's current mode is kept.",
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{stringvalidator.OneOf(
					string(api.AccountSettingsPqMlkemModeOff),
					string(api.AccountSettingsPqMlkemModePermissive),
					string(api.AccountSettingsPqMlkemModeStrict),
				)},
			},
		},
	}
}

func (r *AccountSettings) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// accountAPIToTerraform copies an API account's settings into the Terraform
// model. A response without extra settings reads as all of them off.
func accountAPIToTerraform(ctx context.Context, account *api.Account, data *AccountSettingsModel) diag.Diagnostics {
	var ret diag.Diagnostics
	var extra api.AccountExtraSettings
	if account.Settings.Extra != nil {
		extra = *account.Settings.Extra
	}
	data.Id = types.StringValue(account.Id)
	data.JwtAllowGroups, ret = sortedStringListPointer(ctx, data.JwtAllowGroups, account.Settings.JwtAllowGroups)
	data.JwtGroupsClaimName = types.StringPointerValue(account.Settings.JwtGroupsClaimName)
	data.PeerLoginExpiration = types.Int32Value(int32(account.Settings.PeerLoginExpiration))
	data.PeerInactivityExpiration = types.Int32Value(int32(account.Settings.PeerInactivityExpiration))
	data.PeerLoginExpirationEnabled = types.BoolValue(account.Settings.PeerLoginExpirationEnabled)
	data.PeerInactivityExpirationEnabled = types.BoolValue(account.Settings.PeerInactivityExpirationEnabled)
	data.RegularUsersViewBlocked = types.BoolValue(account.Settings.RegularUsersViewBlocked)
	data.GroupsPropagationEnabled = types.BoolPointerValue(account.Settings.GroupsPropagationEnabled)
	data.JwtGroupsEnabled = types.BoolPointerValue(account.Settings.JwtGroupsEnabled)
	data.RoutingPeerDnsResolutionEnabled = types.BoolPointerValue(account.Settings.RoutingPeerDnsResolutionEnabled)
	data.PeerApprovalEnabled = types.BoolValue(extra.PeerApprovalEnabled)
	data.NetworkTrafficLogsEnabled = types.BoolValue(extra.NetworkTrafficLogsEnabled)
	data.NetworkTrafficPacketCounterEnabled = types.BoolValue(extra.NetworkTrafficPacketCounterEnabled)
	data.AutoUpdateVersion = types.StringPointerValue(account.Settings.AutoUpdateVersion)
	data.DnsDomain = types.StringPointerValue(account.Settings.DnsDomain)
	data.NetworkRange = types.StringPointerValue(account.Settings.NetworkRange)
	data.LazyConnectionEnabled = types.BoolPointerValue(account.Settings.LazyConnectionEnabled)
	data.UserApprovalRequired = types.BoolValue(extra.UserApprovalRequired)
	logsGroups, d := sortedStringList(ctx, data.NetworkTrafficLogsGroups, extra.NetworkTrafficLogsGroups)
	ret.Append(d...)
	data.NetworkTrafficLogsGroups = logsGroups
	data.PeerExposeEnabled = types.BoolValue(account.Settings.PeerExposeEnabled)
	data.PeerExposeGroups, d = sortedStringList(ctx, data.PeerExposeGroups, account.Settings.PeerExposeGroups)
	ret.Append(d...)
	// A server older than 0.85.0 does not report a mode and enforces no minimum,
	// which is what off means, so a configured off stays.
	if account.Settings.PqMlkemMode != nil || data.PqMlkemMode.ValueString() != string(api.AccountSettingsPqMlkemModeOff) {
		data.PqMlkemMode = types.StringPointerValue((*string)(account.Settings.PqMlkemMode))
	}
	return ret
}

// checkPqMlkemMode refuses a minimum mode the server cannot enforce. A server
// without the setting saves the rest of the request and ignores the mode.
func checkPqMlkemMode(account *api.Account, data AccountSettingsModel) diag.Diagnostics {
	var ret diag.Diagnostics
	switch api.AccountSettingsPqMlkemMode(data.PqMlkemMode.ValueString()) {
	case api.AccountSettingsPqMlkemModePermissive, api.AccountSettingsPqMlkemModeStrict:
		if account.Settings.PqMlkemMode == nil {
			ret.AddAttributeError(path.Root("pq_mlkem_mode"), "Unsupported pq_mlkem_mode",
				fmt.Sprintf("%q requires NetBird 0.85.0 or later: the management server does not report this setting. No settings were changed.", data.PqMlkemMode.ValueString()))
		}
	}
	return ret
}

// accountByID returns the listed account with the given ID. The update request
// starts from that account's settings, so it must be the account being updated,
// not whichever one the list returns first.
func accountByID(accounts []api.Account, id string) (*api.Account, error) {
	idx := slices.IndexFunc(accounts, func(a api.Account) bool { return a.Id == id })
	if idx < 0 {
		return nil, fmt.Errorf("account %s is not among the %d accounts the management server lists", id, len(accounts))
	}
	return &accounts[idx], nil
}

// accountTerraformToAPI builds the update request for the account's settings.
// The management server builds the stored settings from the request alone and
// saves every column, so a field missing from the request is reset. The
// request therefore starts from the account's current settings, and fields
// this resource does not model keep their values.
func accountTerraformToAPI(ctx context.Context, account *api.Account, data AccountSettingsModel) api.AccountRequest {
	settings := account.Settings
	// Read-only in the API schema: the server computes them and does not read
	// them from a request.
	settings.EmbeddedIdpEnabled = nil
	settings.LocalAuthDisabled = nil

	var extra api.AccountExtraSettings
	if account.Settings.Extra != nil {
		extra = *account.Settings.Extra
	}
	extra.NetworkTrafficLogsEnabled = boolDefault(data.NetworkTrafficLogsEnabled, extra.NetworkTrafficLogsEnabled)
	extra.NetworkTrafficPacketCounterEnabled = boolDefault(data.NetworkTrafficPacketCounterEnabled, extra.NetworkTrafficPacketCounterEnabled)
	extra.PeerApprovalEnabled = boolDefault(data.PeerApprovalEnabled, extra.PeerApprovalEnabled)
	extra.UserApprovalRequired = boolDefault(data.UserApprovalRequired, extra.UserApprovalRequired)
	extra.NetworkTrafficLogsGroups = stringListDefault(ctx, data.NetworkTrafficLogsGroups, extra.NetworkTrafficLogsGroups)
	settings.Extra = &extra

	settings.GroupsPropagationEnabled = boolDefaultPointer(data.GroupsPropagationEnabled, account.Settings.GroupsPropagationEnabled)
	settings.JwtAllowGroups = stringListDefaultPointer(ctx, data.JwtAllowGroups, account.Settings.JwtAllowGroups)
	settings.JwtGroupsClaimName = stringDefaultPointer(data.JwtGroupsClaimName, account.Settings.JwtGroupsClaimName)
	settings.JwtGroupsEnabled = boolDefaultPointer(data.JwtGroupsEnabled, account.Settings.JwtGroupsEnabled)
	settings.PeerInactivityExpiration = int(int32Default(data.PeerInactivityExpiration, int32(account.Settings.PeerInactivityExpiration)))
	settings.PeerInactivityExpirationEnabled = boolDefault(data.PeerInactivityExpirationEnabled, account.Settings.PeerInactivityExpirationEnabled)
	settings.PeerLoginExpiration = int(int32Default(data.PeerLoginExpiration, int32(account.Settings.PeerLoginExpiration)))
	settings.PeerLoginExpirationEnabled = boolDefault(data.PeerLoginExpirationEnabled, account.Settings.PeerLoginExpirationEnabled)
	settings.RegularUsersViewBlocked = boolDefault(data.RegularUsersViewBlocked, account.Settings.RegularUsersViewBlocked)
	settings.RoutingPeerDnsResolutionEnabled = boolDefaultPointer(data.RoutingPeerDnsResolutionEnabled, account.Settings.RoutingPeerDnsResolutionEnabled)
	settings.AutoUpdateVersion = stringDefaultPointer(data.AutoUpdateVersion, account.Settings.AutoUpdateVersion)
	settings.DnsDomain = stringDefaultPointer(data.DnsDomain, account.Settings.DnsDomain)
	settings.NetworkRange = stringDefaultPointer(data.NetworkRange, account.Settings.NetworkRange)
	settings.LazyConnectionEnabled = boolDefaultPointer(data.LazyConnectionEnabled, account.Settings.LazyConnectionEnabled)
	settings.PeerExposeEnabled = boolDefault(data.PeerExposeEnabled, account.Settings.PeerExposeEnabled)
	settings.PeerExposeGroups = stringListDefault(ctx, data.PeerExposeGroups, account.Settings.PeerExposeGroups)
	// Left out when not configured: unlike the other fields, the server keeps the
	// current mode when a request omits it.
	settings.PqMlkemMode = (*api.AccountSettingsPqMlkemMode)(stringDefaultPointer(data.PqMlkemMode, nil))

	return api.AccountRequest{Settings: settings}
}

func (r *AccountSettings) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data AccountSettingsModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	accounts, err := r.client.Accounts.List(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error getting AccountSettings", err.Error())
		return
	}

	account := &accounts[0]

	resp.Diagnostics.Append(checkPqMlkemMode(account, data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateRequest := accountTerraformToAPI(ctx, account, data)

	account, err = r.client.Accounts.Update(ctx, account.Id, updateRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error updating AccountSettings", err.Error())
		return
	}

	resp.Diagnostics.Append(accountAPIToTerraform(ctx, account, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Save data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AccountSettings) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AccountSettingsModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	accounts, err := r.client.Accounts.List(ctx)
	account := &accounts[0]

	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			resp.State.RemoveResource(ctx)
			return
		} else {
			resp.Diagnostics.AddError("Error getting AccountSettings", err.Error())
		}
		return
	}

	resp.Diagnostics.Append(accountAPIToTerraform(ctx, account, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AccountSettings) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data AccountSettingsModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	if data.Id.ValueString() == "" {
		r.Create(ctx, resource.CreateRequest{Config: req.Config, Plan: req.Plan, ProviderMeta: req.ProviderMeta}, (*resource.CreateResponse)(resp))
		return
	}

	accounts, err := r.client.Accounts.List(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error getting AccountSettings", err.Error())
		return
	}
	account, err := accountByID(accounts, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Account not found", err.Error())
		return
	}

	resp.Diagnostics.Append(checkPqMlkemMode(account, data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateRequest := accountTerraformToAPI(ctx, account, data)

	account, err = r.client.Accounts.Update(ctx, data.Id.ValueString(), updateRequest)

	if err != nil {
		resp.Diagnostics.AddError("Error updating AccountSettings", err.Error())
		return
	}

	resp.Diagnostics.Append(accountAPIToTerraform(ctx, account, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *AccountSettings) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Do nothing
}

func (r *AccountSettings) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
