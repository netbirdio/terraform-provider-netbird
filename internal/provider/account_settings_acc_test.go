//go:build e2e

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	netbird "github.com/netbirdio/netbird/shared/management/client/rest"
	"github.com/netbirdio/netbird/shared/management/http/api"
)

func Test_Account_Create(t *testing.T) {
	env := testE2E(t)
	rName := "acc" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	rNameFull := "netbird_account_settings." + rName
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				ResourceName: rName,
				Config:       testAccountResource(rName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "id", env.AccountID),
					resource.TestCheckResourceAttr(rNameFull, "jwt_groups_enabled", "false"),
					func(s *terraform.State) error {
						accounts, err := testClient().Accounts.List(context.Background())
						if err != nil {
							return err
						}
						if len(accounts) == 0 {
							return fmt.Errorf("no accounts on the management server")
						}
						// By ID rather than by position: the assertion above is
						// about env.AccountID, so comparing settings from
						// whichever account happened to be listed first would
						// check a different account than the resource manages.
						idx := slices.IndexFunc(accounts, func(a api.Account) bool { return a.Id == env.AccountID })
						if idx < 0 {
							return fmt.Errorf("account %s is not among the %d accounts on the management server", env.AccountID, len(accounts))
						}
						settings := accounts[idx].Settings
						attrs := s.RootModule().Resources[rNameFull].Primary.Attributes
						return matchPairs(map[string][]any{
							"peer_login_expiration":              {attrs["peer_login_expiration"], fmt.Sprint(settings.PeerLoginExpiration)},
							"peer_inactivity_expiration":         {attrs["peer_inactivity_expiration"], fmt.Sprint(settings.PeerInactivityExpiration)},
							"peer_login_expiration_enabled":      {attrs["peer_login_expiration_enabled"], fmt.Sprint(settings.PeerLoginExpirationEnabled)},
							"peer_inactivity_expiration_enabled": {attrs["peer_inactivity_expiration_enabled"], fmt.Sprint(settings.PeerInactivityExpirationEnabled)},
							"regular_users_view_blocked":         {attrs["regular_users_view_blocked"], fmt.Sprint(settings.RegularUsersViewBlocked)},
							"groups_propagation_enabled":         {attrs["groups_propagation_enabled"], fmt.Sprint(valOr(settings.GroupsPropagationEnabled, false))},
							"jwt_groups_enabled":                 {attrs["jwt_groups_enabled"], fmt.Sprint(valOr(settings.JwtGroupsEnabled, false))},
							"routing_peer_dns_resolution_enabled": {attrs["routing_peer_dns_resolution_enabled"],
								fmt.Sprint(valOr(settings.RoutingPeerDnsResolutionEnabled, false))},
						})
					},
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func Test_Account_Update(t *testing.T) {
	env := testE2E(t)
	rName := "acc" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	rNameFull := "netbird_account_settings." + rName
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				ResourceName: rName,
				Config:       testAccountResourceWithJWT(rName, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "id", env.AccountID),
					resource.TestCheckResourceAttr(rNameFull, "jwt_groups_enabled", "true"),
				),
				Destroy: false,
			},
			{
				ResourceName: rName,
				Config:       testAccountResourceWithJWT(rName, false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "id", env.AccountID),
					resource.TestCheckResourceAttr(rNameFull, "jwt_groups_enabled", "false"),
				),
			},
		},
	})
}

// Test_Account_Update_KeepsUnmodeledSettings sets settings the resource does
// not model through the API, then applies a change to a modeled one. The
// server rebuilds the settings from the update request, so the apply keeps
// them only if the provider carries them into the request.
func Test_Account_Update_KeepsUnmodeledSettings(t *testing.T) {
	env := testE2E(t)
	rName := "acc" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	rNameFull := "netbird_account_settings." + rName
	original, err := testAccountSettings(env.AccountID)
	if err != nil {
		t.Fatalf("could not read the account's settings: %v", err)
	}
	t.Cleanup(func() {
		if err := setUnmodeledAccountSettings(env.AccountID, original.MetricsPushEnabled, original.AutoUpdateAlways); err != nil {
			t.Errorf("could not restore the unmodeled settings: %v", err)
		}
	})
	enabled := true
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccountResourceWithJWT(rName, true),
				Check:  resource.TestCheckResourceAttr(rNameFull, "jwt_groups_enabled", "true"),
			},
			{
				PreConfig: func() {
					if err := setUnmodeledAccountSettings(env.AccountID, &enabled, &enabled); err != nil {
						t.Fatalf("could not set the unmodeled settings: %v", err)
					}
				},
				Config:           testAccountResourceWithJWT(rName, false),
				ConfigPlanChecks: updatesInPlace(rNameFull),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "jwt_groups_enabled", "false"),
					func(s *terraform.State) error {
						settings, err := testAccountSettings(env.AccountID)
						if err != nil {
							return err
						}
						return matchPairs(map[string][]any{
							"jwt_groups_enabled":   {false, valOr(settings.JwtGroupsEnabled, true)},
							"metrics_push_enabled": {true, valOr(settings.MetricsPushEnabled, false)},
							"auto_update_always":   {true, valOr(settings.AutoUpdateAlways, false)},
						})
					},
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Test_Account_PeerHostnameCollisionRejected turns the setting on and off and
// checks the server holds it, then checks the server acts on it: with the
// setting on, renaming peer1 to peer2's name must fail instead of giving peer1
// a suffixed DNS label.
func Test_Account_PeerHostnameCollisionRejected(t *testing.T) {
	env := testE2E(t)
	rName := "acc" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	rNameFull := "netbird_account_settings." + rName
	dataSourceName := "data.netbird_account_settings." + rName
	peer1 := testPeerID(t, "peer1")
	original, err := testAccountSettings(env.AccountID)
	if err != nil {
		t.Fatalf("could not read the account's settings: %v", err)
	}
	t.Cleanup(func() {
		if err := setAccountPeerHostnameCollisionRejected(env.AccountID, valOr(original.PeerHostnameCollisionRejected, false)); err != nil {
			t.Errorf("could not restore peer_hostname_collision_rejected: %v", err)
		}
	})
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		// Account settings are a singleton with a no-op Delete: destroying the
		// resource must leave the last applied value on the server.
		CheckDestroy: testCheckAccountPeerHostnameCollisionRejected(env.AccountID, false),
		Steps: []resource.TestStep{
			{
				Config: testAccountResourceWithPeerHostnameCollisionRejected(rName, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "id", env.AccountID),
					resource.TestCheckResourceAttr(rNameFull, "peer_hostname_collision_rejected", "true"),
					resource.TestCheckResourceAttr(dataSourceName, "peer_hostname_collision_rejected", "true"),
					testCheckAccountPeerHostnameCollisionRejected(env.AccountID, true),
					testCheckPeerRenameRejected(peer1, "peer2"),
				),
			},
			{
				Config:           testAccountResourceWithPeerHostnameCollisionRejected(rName, false),
				ConfigPlanChecks: updatesInPlace(rNameFull),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "peer_hostname_collision_rejected", "false"),
					resource.TestCheckResourceAttr(dataSourceName, "peer_hostname_collision_rejected", "false"),
					testCheckAccountPeerHostnameCollisionRejected(env.AccountID, false),
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Test_Account_PeerHostnameCollisionRejected_Unset checks that a configuration
// without the attribute keeps a value set elsewhere, since the server rebuilds
// the settings from the update request.
func Test_Account_PeerHostnameCollisionRejected_Unset(t *testing.T) {
	env := testE2E(t)
	rName := "acc" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	rNameFull := "netbird_account_settings." + rName
	original, err := testAccountSettings(env.AccountID)
	if err != nil {
		t.Fatalf("could not read the account's settings: %v", err)
	}
	t.Cleanup(func() {
		if err := setAccountPeerHostnameCollisionRejected(env.AccountID, valOr(original.PeerHostnameCollisionRejected, false)); err != nil {
			t.Errorf("could not restore peer_hostname_collision_rejected: %v", err)
		}
	})
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		// The value set outside the configuration must survive the no-op Delete.
		CheckDestroy: testCheckAccountPeerHostnameCollisionRejected(env.AccountID, true),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					if err := setAccountPeerHostnameCollisionRejected(env.AccountID, true); err != nil {
						t.Fatalf("could not set peer_hostname_collision_rejected: %v", err)
					}
				},
				Config: testAccountResourceWithJWT(rName, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "peer_hostname_collision_rejected", "true"),
					testCheckAccountPeerHostnameCollisionRejected(env.AccountID, true),
				),
			},
			{
				Config:           testAccountResourceWithJWT(rName, false),
				ConfigPlanChecks: updatesInPlace(rNameFull),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(rNameFull, "peer_hostname_collision_rejected", "true"),
					testCheckAccountPeerHostnameCollisionRejected(env.AccountID, true),
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testCheckAccountPeerHostnameCollisionRejected(accountID string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		settings, err := testAccountSettings(accountID)
		if err != nil {
			return err
		}
		if settings.PeerHostnameCollisionRejected == nil {
			return fmt.Errorf("peer_hostname_collision_rejected is null on the server, expected %t", expected)
		}
		if *settings.PeerHostnameCollisionRejected != expected {
			return fmt.Errorf("peer_hostname_collision_rejected is %t on the server, expected %t",
				*settings.PeerHostnameCollisionRejected, expected)
		}
		return nil
	}
}

// testCheckPeerRenameRejected renames one shared peer fixture to another's name
// and expects the server to refuse with its hostname-in-use error; any other
// error fails the check. The fixtures are read-only for the rest of the run, so
// if the rename goes through anyway the check restores the name before it
// reports the failure.
func testCheckPeerRenameRejected(id, takenName string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		ctx := context.Background()
		p, err := testClient().Peers.Get(ctx, id)
		if err != nil {
			return err
		}
		rename := func(name string) error {
			_, err := testClient().Peers.Update(ctx, id, api.PeerRequest{
				Name: name, SshEnabled: p.SshEnabled, LoginExpirationEnabled: p.LoginExpirationEnabled,
			})
			return err
		}
		err = rename(takenName)
		if err == nil {
			if err := rename(p.Name); err != nil {
				return fmt.Errorf("renaming %s to %q went through, and restoring the name failed: %w", p.Name, takenName, err)
			}
			return fmt.Errorf("renaming %s to the taken name %q went through, expected the server to reject it", p.Name, takenName)
		}
		// Management answers a taken name with PermissionDenied (HTTP 403) and
		// "peer with hostname ... is already registered".
		var apiErr *netbird.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden ||
			!strings.Contains(apiErr.Message, "already registered") {
			return fmt.Errorf("renaming %s to the taken name %q failed for another reason: %w", p.Name, takenName, err)
		}
		return nil
	}
}

// setAccountPeerHostnameCollisionRejected sets the value through the API,
// starting from the account's current settings for the same reason as
// setUnmodeledAccountSettings.
func setAccountPeerHostnameCollisionRejected(accountID string, value bool) error {
	settings, err := testAccountSettings(accountID)
	if err != nil {
		return err
	}
	settings.PeerHostnameCollisionRejected = &value
	settings.EmbeddedIdpEnabled = nil
	settings.LocalAuthDisabled = nil
	_, err = testClient().Accounts.Update(context.Background(), accountID, api.AccountRequest{Settings: settings})
	return err
}

func testAccountResourceWithPeerHostnameCollisionRejected(rName string, enabled bool) string {
	return fmt.Sprintf(`resource "netbird_account_settings" "%[1]s" {
peer_hostname_collision_rejected = %[2]v
}

data "netbird_account_settings" "%[1]s" {
depends_on = [netbird_account_settings.%[1]s]
}`, rName, enabled)
}

// testAccountSettings reads the account's settings from the server, by ID.
func testAccountSettings(accountID string) (api.AccountSettings, error) {
	accounts, err := testClient().Accounts.List(context.Background())
	if err != nil {
		return api.AccountSettings{}, err
	}
	idx := slices.IndexFunc(accounts, func(a api.Account) bool { return a.Id == accountID })
	if idx < 0 {
		return api.AccountSettings{}, fmt.Errorf("account %s is not among the %d accounts on the management server", accountID, len(accounts))
	}
	return accounts[idx].Settings, nil
}

// setUnmodeledAccountSettings sets metrics_push_enabled and auto_update_always
// through the API. It sends the account's current settings with only those two
// changed, because the server resets any field an update request leaves out,
// and drops the two read-only fields the server computes.
func setUnmodeledAccountSettings(accountID string, metricsPush, autoUpdateAlways *bool) error {
	settings, err := testAccountSettings(accountID)
	if err != nil {
		return err
	}
	settings.MetricsPushEnabled = metricsPush
	settings.AutoUpdateAlways = autoUpdateAlways
	settings.EmbeddedIdpEnabled = nil
	settings.LocalAuthDisabled = nil
	_, err = testClient().Accounts.Update(context.Background(), accountID, api.AccountRequest{Settings: settings})
	return err
}

func testAccountResource(rName string) string {
	return fmt.Sprintf(`resource "netbird_account_settings" "%s" {}`, rName)
}

func testAccountResourceWithJWT(rName string, enabled bool) string {
	return fmt.Sprintf(`resource "netbird_account_settings" "%s" {
jwt_groups_enabled = %v
}`, rName, enabled)
}
