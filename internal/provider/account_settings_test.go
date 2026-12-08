package provider

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

func Test_accountAPIToTerraform(t *testing.T) {
	cases := []struct {
		resource *api.Account
		expected AccountSettingsModel
	}{
		{
			resource: &api.Account{
				Id: "a",
				Settings: api.AccountSettings{
					AutoUpdateVersion:               nil,
					DnsDomain:                       nil,
					NetworkRange:                    nil,
					LazyConnectionEnabled:           nil,
					GroupsPropagationEnabled:        nil,
					JwtAllowGroups:                  nil,
					JwtGroupsClaimName:              nil,
					JwtGroupsEnabled:                nil,
					PeerInactivityExpiration:        1800,
					PeerInactivityExpirationEnabled: false,
					PeerLoginExpiration:             1800,
					PeerLoginExpirationEnabled:      false,
					RegularUsersViewBlocked:         false,
					RoutingPeerDnsResolutionEnabled: nil,
					PeerExposeEnabled:               false,
					PeerExposeGroups:                nil,
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          false,
						NetworkTrafficPacketCounterEnabled: false,
						PeerApprovalEnabled:                false,
						UserApprovalRequired:               false,
						NetworkTrafficLogsGroups:           nil,
					},
				},
			},
			expected: AccountSettingsModel{
				Id:                                 types.StringValue("a"),
				JwtAllowGroups:                     types.ListNull(types.StringType),
				JwtGroupsClaimName:                 types.StringNull(),
				PeerLoginExpiration:                types.Int32Value(1800),
				PeerInactivityExpiration:           types.Int32Value(1800),
				PeerLoginExpirationEnabled:         types.BoolValue(false),
				PeerInactivityExpirationEnabled:    types.BoolValue(false),
				RegularUsersViewBlocked:            types.BoolValue(false),
				GroupsPropagationEnabled:           types.BoolNull(),
				JwtGroupsEnabled:                   types.BoolNull(),
				RoutingPeerDnsResolutionEnabled:    types.BoolNull(),
				PeerApprovalEnabled:                types.BoolValue(false),
				NetworkTrafficLogsEnabled:          types.BoolValue(false),
				NetworkTrafficPacketCounterEnabled: types.BoolValue(false),
				AutoUpdateVersion:                  types.StringNull(),
				DnsDomain:                          types.StringNull(),
				NetworkRange:                       types.StringNull(),
				LazyConnectionEnabled:              types.BoolNull(),
				UserApprovalRequired:               types.BoolValue(false),
				NetworkTrafficLogsGroups:           types.ListNull(types.StringType),
				PeerExposeEnabled:                  types.BoolValue(false),
				PeerExposeGroups:                   types.ListNull(types.StringType),
			},
		},
		{
			resource: &api.Account{
				Id: "b",
				Settings: api.AccountSettings{
					AutoUpdateVersion:               valPtr("latest"),
					DnsDomain:                       valPtr("custom.com"),
					NetworkRange:                    valPtr("100.64.0.0/10"),
					LazyConnectionEnabled:           valPtr(true),
					GroupsPropagationEnabled:        valPtr(true),
					JwtAllowGroups:                  &[]string{"test"},
					JwtGroupsClaimName:              valPtr("test"),
					JwtGroupsEnabled:                valPtr(true),
					PeerInactivityExpiration:        3600,
					PeerInactivityExpirationEnabled: true,
					PeerLoginExpiration:             3600,
					PeerLoginExpirationEnabled:      true,
					RegularUsersViewBlocked:         true,
					RoutingPeerDnsResolutionEnabled: valPtr(true),
					PeerExposeEnabled:               true,
					PeerExposeGroups:                []string{"group1"},
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          true,
						NetworkTrafficPacketCounterEnabled: true,
						PeerApprovalEnabled:                true,
						UserApprovalRequired:               true,
						NetworkTrafficLogsGroups:           []string{"group1"},
					},
				},
			},
			expected: AccountSettingsModel{
				Id:                                 types.StringValue("b"),
				JwtAllowGroups:                     types.ListValueMust(types.StringType, []attr.Value{types.StringValue("test")}),
				JwtGroupsClaimName:                 types.StringValue("test"),
				PeerLoginExpiration:                types.Int32Value(3600),
				PeerInactivityExpiration:           types.Int32Value(3600),
				PeerLoginExpirationEnabled:         types.BoolValue(true),
				PeerInactivityExpirationEnabled:    types.BoolValue(true),
				RegularUsersViewBlocked:            types.BoolValue(true),
				GroupsPropagationEnabled:           types.BoolValue(true),
				JwtGroupsEnabled:                   types.BoolValue(true),
				RoutingPeerDnsResolutionEnabled:    types.BoolValue(true),
				PeerApprovalEnabled:                types.BoolValue(true),
				NetworkTrafficLogsEnabled:          types.BoolValue(true),
				NetworkTrafficPacketCounterEnabled: types.BoolValue(true),
				AutoUpdateVersion:                  types.StringValue("latest"),
				DnsDomain:                          types.StringValue("custom.com"),
				NetworkRange:                       types.StringValue("100.64.0.0/10"),
				LazyConnectionEnabled:              types.BoolValue(true),
				UserApprovalRequired:               types.BoolValue(true),
				NetworkTrafficLogsGroups:           types.ListValueMust(types.StringType, []attr.Value{types.StringValue("group1")}),
				PeerExposeEnabled:                  types.BoolValue(true),
				PeerExposeGroups:                   types.ListValueMust(types.StringType, []attr.Value{types.StringValue("group1")}),
			},
		},
	}

	for _, c := range cases {
		var out AccountSettingsModel
		outDiag := accountAPIToTerraform(context.Background(), c.resource, &out)
		if outDiag.HasError() {
			t.Fatalf("Expected no error diagnostics, found %d errors", outDiag.ErrorsCount())
		}

		if !reflect.DeepEqual(out, c.expected) {
			t.Fatalf("Expected:\n%#v\nFound:\n%#v", c.expected, out)
		}
	}
}

func Test_accountTerraformToAPI(t *testing.T) {
	cases := []struct {
		currentAccount *api.Account
		data           AccountSettingsModel
		expected       api.AccountRequest
	}{
		{
			currentAccount: &api.Account{
				Id: "a1",
				Settings: api.AccountSettings{
					AutoUpdateVersion:               nil,
					DnsDomain:                       nil,
					NetworkRange:                    nil,
					LazyConnectionEnabled:           nil,
					GroupsPropagationEnabled:        nil,
					JwtAllowGroups:                  nil,
					JwtGroupsClaimName:              nil,
					JwtGroupsEnabled:                nil,
					PeerInactivityExpiration:        1800,
					PeerInactivityExpirationEnabled: false,
					PeerLoginExpiration:             1800,
					PeerLoginExpirationEnabled:      false,
					RegularUsersViewBlocked:         false,
					RoutingPeerDnsResolutionEnabled: nil,
					PeerExposeEnabled:               false,
					PeerExposeGroups:                nil,
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          false,
						NetworkTrafficPacketCounterEnabled: false,
						PeerApprovalEnabled:                false,
						UserApprovalRequired:               false,
						NetworkTrafficLogsGroups:           nil,
					},
				},
			},
			data: AccountSettingsModel{
				Id:                  types.StringValue("a1"),
				PeerLoginExpiration: types.Int32Value(3600),
			},
			expected: api.AccountRequest{
				Settings: api.AccountSettings{
					AutoUpdateVersion:               nil,
					DnsDomain:                       nil,
					NetworkRange:                    nil,
					LazyConnectionEnabled:           nil,
					GroupsPropagationEnabled:        nil,
					JwtAllowGroups:                  nil,
					JwtGroupsClaimName:              nil,
					JwtGroupsEnabled:                nil,
					PeerInactivityExpiration:        1800,
					PeerInactivityExpirationEnabled: false,
					PeerLoginExpiration:             3600,
					PeerLoginExpirationEnabled:      false,
					RegularUsersViewBlocked:         false,
					RoutingPeerDnsResolutionEnabled: nil,
					PeerExposeEnabled:               false,
					PeerExposeGroups:                nil,
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          false,
						NetworkTrafficPacketCounterEnabled: false,
						PeerApprovalEnabled:                false,
						UserApprovalRequired:               false,
						NetworkTrafficLogsGroups:           nil,
					},
				},
			},
		},
		{
			currentAccount: &api.Account{
				Id: "a2",
				Settings: api.AccountSettings{
					AutoUpdateVersion:               nil,
					DnsDomain:                       nil,
					NetworkRange:                    nil,
					LazyConnectionEnabled:           nil,
					GroupsPropagationEnabled:        nil,
					JwtAllowGroups:                  nil,
					JwtGroupsClaimName:              nil,
					JwtGroupsEnabled:                nil,
					PeerInactivityExpiration:        1800,
					PeerInactivityExpirationEnabled: false,
					PeerLoginExpiration:             1800,
					PeerLoginExpirationEnabled:      false,
					RegularUsersViewBlocked:         false,
					RoutingPeerDnsResolutionEnabled: nil,
					PeerExposeEnabled:               false,
					PeerExposeGroups:                nil,
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          false,
						NetworkTrafficPacketCounterEnabled: false,
						PeerApprovalEnabled:                false,
						UserApprovalRequired:               false,
						NetworkTrafficLogsGroups:           nil,
					},
				},
			},
			data: AccountSettingsModel{
				Id:                                 types.StringValue("a2"),
				PeerLoginExpiration:                types.Int32Value(3600),
				PeerLoginExpirationEnabled:         types.BoolValue(true),
				JwtAllowGroups:                     types.ListValueMust(types.StringType, []attr.Value{types.StringValue("g1")}),
				NetworkTrafficLogsEnabled:          types.BoolValue(true),
				PeerInactivityExpirationEnabled:    types.BoolValue(true),
				RegularUsersViewBlocked:            types.BoolValue(true),
				GroupsPropagationEnabled:           types.BoolValue(true),
				JwtGroupsEnabled:                   types.BoolValue(true),
				RoutingPeerDnsResolutionEnabled:    types.BoolValue(true),
				PeerApprovalEnabled:                types.BoolValue(true),
				NetworkTrafficPacketCounterEnabled: types.BoolValue(true),
				PeerInactivityExpiration:           types.Int32Value(3600),
				JwtGroupsClaimName:                 types.StringValue("name"),
				AutoUpdateVersion:                  types.StringValue("latest"),
				DnsDomain:                          types.StringValue("custom.com"),
				NetworkRange:                       types.StringValue("100.64.0.0/10"),
				LazyConnectionEnabled:              types.BoolValue(true),
				UserApprovalRequired:               types.BoolValue(true),
				NetworkTrafficLogsGroups:           types.ListValueMust(types.StringType, []attr.Value{types.StringValue("group1")}),
				PeerExposeEnabled:                  types.BoolValue(true),
				PeerExposeGroups:                   types.ListValueMust(types.StringType, []attr.Value{types.StringValue("group1")}),
			},
			expected: api.AccountRequest{
				Settings: api.AccountSettings{
					AutoUpdateVersion:               valPtr("latest"),
					DnsDomain:                       valPtr("custom.com"),
					NetworkRange:                    valPtr("100.64.0.0/10"),
					LazyConnectionEnabled:           valPtr(true),
					GroupsPropagationEnabled:        valPtr(true),
					JwtAllowGroups:                  &[]string{"g1"},
					JwtGroupsClaimName:              valPtr("name"),
					JwtGroupsEnabled:                valPtr(true),
					PeerInactivityExpiration:        3600,
					PeerInactivityExpirationEnabled: true,
					PeerLoginExpiration:             3600,
					PeerLoginExpirationEnabled:      true,
					RegularUsersViewBlocked:         true,
					RoutingPeerDnsResolutionEnabled: valPtr(true),
					PeerExposeEnabled:               true,
					PeerExposeGroups:                []string{"group1"},
					Extra: &api.AccountExtraSettings{
						NetworkTrafficLogsEnabled:          true,
						NetworkTrafficPacketCounterEnabled: true,
						PeerApprovalEnabled:                true,
						UserApprovalRequired:               true,
						NetworkTrafficLogsGroups:           []string{"group1"},
					},
				},
			},
		},
	}

	for _, c := range cases {
		out := accountTerraformToAPI(context.Background(), c.currentAccount, c.data)

		if !reflect.DeepEqual(out, c.expected) {
			t.Fatalf("Expected:\n%#v\nFound:\n%#v", c.expected, out)
		}
	}
}

func Test_accountTerraformToAPI_keepsUnmodeledSettings(t *testing.T) {
	enabled := true
	groups := []string{"group6"}
	v6Range := "fd00:1234:5678::/64"
	account := &api.Account{
		Id: "a",
		Settings: api.AccountSettings{
			AgentNetworkOnly:              &enabled,
			AutoUpdateAlways:              &enabled,
			DashboardFeatures:             &api.AccountDashboardFeatures{AgentNetwork: &enabled},
			EmbeddedIdpEnabled:            &enabled,
			LocalAuthDisabled:             &enabled,
			Ipv6EnabledGroups:             &groups,
			LocalMfaEnabled:               &enabled,
			MetricsPushEnabled:            &enabled,
			NetworkRangeV6:                &v6Range,
			PeerHostnameCollisionRejected: &enabled,
			Extra:                         &api.AccountExtraSettings{UserEmailMappingEnabled: &enabled},
		},
	}
	data := AccountSettingsModel{
		Id:               types.StringValue("a"),
		JwtGroupsEnabled: types.BoolValue(true),
	}

	out := accountTerraformToAPI(context.Background(), account, data).Settings

	if out.JwtGroupsEnabled == nil || !*out.JwtGroupsEnabled {
		t.Fatalf("jwt_groups_enabled: expected true, found %v", out.JwtGroupsEnabled)
	}
	if out.EmbeddedIdpEnabled != nil || out.LocalAuthDisabled != nil {
		t.Errorf("read-only fields: expected none in the request, found embedded_idp_enabled %v, local_auth_disabled %v",
			out.EmbeddedIdpEnabled, out.LocalAuthDisabled)
	}
	for name, v := range map[string]*bool{
		"agent_network_only":               out.AgentNetworkOnly,
		"auto_update_always":               out.AutoUpdateAlways,
		"local_mfa_enabled":                out.LocalMfaEnabled,
		"metrics_push_enabled":             out.MetricsPushEnabled,
		"dashboard_features.agent_network": dashboardAgentNetwork(out.DashboardFeatures),
		"peer_hostname_collision_rejected": out.PeerHostnameCollisionRejected,
		"extra.user_email_mapping_enabled": out.Extra.UserEmailMappingEnabled,
	} {
		if v == nil || !*v {
			t.Errorf("%s: expected the account's true to be kept, found %v", name, v)
		}
	}
	if out.Ipv6EnabledGroups == nil || !reflect.DeepEqual(*out.Ipv6EnabledGroups, groups) {
		t.Errorf("ipv6_enabled_groups: expected %v, found %v", groups, out.Ipv6EnabledGroups)
	}
	if out.NetworkRangeV6 == nil || *out.NetworkRangeV6 != v6Range {
		t.Errorf("network_range_v6: expected %s, found %v", v6Range, out.NetworkRangeV6)
	}
}

func Test_accountTerraformToAPI_withoutExtra(t *testing.T) {
	account := &api.Account{Id: "a"}
	data := AccountSettingsModel{
		Id:                       types.StringValue("a"),
		PeerApprovalEnabled:      types.BoolValue(true),
		NetworkTrafficLogsGroups: types.ListNull(types.StringType),
	}

	out := accountTerraformToAPI(context.Background(), account, data).Settings

	if out.Extra == nil || !out.Extra.PeerApprovalEnabled {
		t.Fatalf("extra: expected peer_approval_enabled true, found %#v", out.Extra)
	}
}

func Test_accountTerraformToAPI_pqMlkemMode(t *testing.T) {
	permissive, strict := api.AccountSettingsPqMlkemModePermissive, api.AccountSettingsPqMlkemModeStrict
	cases := []struct {
		name       string
		current    *api.AccountSettingsPqMlkemMode
		configured types.String
		expected   *api.AccountSettingsPqMlkemMode
	}{
		{"configured", &permissive, types.StringValue("strict"), &strict},
		{"not configured", &strict, types.StringUnknown(), nil},
		{"null", &strict, types.StringNull(), nil},
		{"not configured, server without the setting", nil, types.StringUnknown(), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			account := &api.Account{Id: "a", Settings: api.AccountSettings{PqMlkemMode: c.current}}
			out := accountTerraformToAPI(context.Background(), account, AccountSettingsModel{PqMlkemMode: c.configured})
			expected := types.StringPointerValue((*string)(c.expected))
			if found := types.StringPointerValue((*string)(out.Settings.PqMlkemMode)); !found.Equal(expected) {
				t.Errorf("expected %s, found %s", expected, found)
			}
		})
	}
}

func Test_accountAPIToTerraform_pqMlkemMode(t *testing.T) {
	strict := api.AccountSettingsPqMlkemModeStrict
	// Unknown is what an apply starts from when the mode is not configured.
	for _, c := range []struct {
		name     string
		prior    types.String
		mode     *api.AccountSettingsPqMlkemMode
		expected types.String
	}{
		{"reported", types.StringUnknown(), &strict, types.StringValue("strict")},
		{"reported, differs from off", types.StringValue("off"), &strict, types.StringValue("strict")},
		{"server without the setting", types.StringUnknown(), nil, types.StringNull()},
		{"server without the setting, off", types.StringValue("off"), nil, types.StringValue("off")},
		{"server without the setting, strict", types.StringValue("strict"), nil, types.StringNull()},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := AccountSettingsModel{PqMlkemMode: c.prior}
			account := &api.Account{Id: "a", Settings: api.AccountSettings{PqMlkemMode: c.mode}}
			if d := accountAPIToTerraform(context.Background(), account, &data); d.HasError() {
				t.Fatalf("Expected no error diagnostics, found %d errors", d.ErrorsCount())
			}
			if !data.PqMlkemMode.Equal(c.expected) {
				t.Errorf("expected %s, found %s", c.expected, data.PqMlkemMode)
			}
		})
	}
}

func Test_checkPqMlkemMode(t *testing.T) {
	off := api.AccountSettingsPqMlkemModeOff
	for _, c := range []struct {
		name       string
		current    *api.AccountSettingsPqMlkemMode
		configured types.String
		refused    bool
	}{
		{"strict", &off, types.StringValue("strict"), false},
		{"server without the setting, strict", nil, types.StringValue("strict"), true},
		{"server without the setting, permissive", nil, types.StringValue("permissive"), true},
		{"server without the setting, off", nil, types.StringValue("off"), false},
		{"server without the setting, not configured", nil, types.StringUnknown(), false},
		{"server without the setting, null", nil, types.StringNull(), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			account := &api.Account{Id: "a", Settings: api.AccountSettings{PqMlkemMode: c.current}}
			if d := checkPqMlkemMode(account, AccountSettingsModel{PqMlkemMode: c.configured}); d.HasError() != c.refused {
				t.Errorf("expected refused %t, found %v", c.refused, d)
			}
		})
	}
}

func Test_accountAPIToTerraform_withoutExtra(t *testing.T) {
	account := &api.Account{Id: "a"}
	var data AccountSettingsModel

	if d := accountAPIToTerraform(context.Background(), account, &data); d.HasError() {
		t.Fatalf("Expected no error diagnostics, found %d errors", d.ErrorsCount())
	}

	for name, v := range map[string]types.Bool{
		"peer_approval_enabled":                  data.PeerApprovalEnabled,
		"network_traffic_logs_enabled":           data.NetworkTrafficLogsEnabled,
		"network_traffic_packet_counter_enabled": data.NetworkTrafficPacketCounterEnabled,
		"user_approval_required":                 data.UserApprovalRequired,
	} {
		if !v.Equal(types.BoolValue(false)) {
			t.Errorf("%s: expected false for an account without extra settings, found %s", name, v)
		}
	}
}

func Test_accountByID(t *testing.T) {
	accounts := []api.Account{{Id: "first"}, {Id: "managed"}}

	got, err := accountByID(accounts, "managed")
	if err != nil || got.Id != "managed" {
		t.Fatalf("expected account managed, found %v (err %v)", got, err)
	}
	if _, err := accountByID(accounts, "missing"); err == nil {
		t.Fatalf("expected an error for an account the list does not hold")
	}
	if _, err := accountByID(nil, "managed"); err == nil {
		t.Fatalf("expected an error for an empty list")
	}
}

// dashboardAgentNetwork reads dashboard_features.agent_network, nil when the
// features object is absent.
func dashboardAgentNetwork(f *api.AccountDashboardFeatures) *bool {
	if f == nil {
		return nil
	}
	return f.AgentNetwork
}
