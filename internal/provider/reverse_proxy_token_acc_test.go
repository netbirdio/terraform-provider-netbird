//go:build e2e

package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/netbirdio/netbird/shared/management/http/api"
)

func Test_ReverseProxyToken_Create(t *testing.T) {
	testE2E(t)
	rName := "pt" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	rNameFull := "netbird_reverse_proxy_token." + rName
	var createdID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testCheckReverseProxyTokenRevoked(&createdID),
		Steps: []resource.TestStep{
			{
				Config: testReverseProxyTokenResource(rName, rName, "expires_in = 86400"),
				Check: resource.ComposeAggregateTestCheckFunc(
					testRecordID(rNameFull, &createdID),
					resource.TestCheckResourceAttrSet(rNameFull, "token"),
					resource.TestCheckResourceAttrSet(rNameFull, "created_at"),
					resource.TestCheckResourceAttrSet(rNameFull, "expires_at"),
					resource.TestCheckResourceAttr(rNameFull, "name", rName),
					resource.TestCheckResourceAttr(rNameFull, "expires_in", "86400"),
					func(s *terraform.State) error {
						token, err := testReverseProxyToken(createdID)
						if err != nil {
							return err
						}
						if token.ExpiresAt == nil {
							return errors.New("expires_at is null on the server, expected a one day lifetime")
						}
						return matchPairs(map[string][]any{
							"name":     {rName, token.Name},
							"revoked":  {false, token.Revoked},
							"lifetime": {24 * time.Hour, token.ExpiresAt.Sub(token.CreatedAt).Round(time.Second)},
						})
					},
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
				// The API returns the plaintext token only from create.
				ImportStateVerifyIgnore: []string{"token"},
			},
		},
	})
}

func Test_ReverseProxyToken_NeverExpires(t *testing.T) {
	testE2E(t)
	rName := "pt" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	rNameFull := "netbird_reverse_proxy_token." + rName
	var createdID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testCheckReverseProxyTokenRevoked(&createdID),
		Steps: []resource.TestStep{
			{
				Config: testReverseProxyTokenResource(rName, rName, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					testRecordID(rNameFull, &createdID),
					resource.TestCheckNoResourceAttr(rNameFull, "expires_in"),
					resource.TestCheckNoResourceAttr(rNameFull, "expires_at"),
					func(s *terraform.State) error {
						token, err := testReverseProxyToken(createdID)
						if err != nil {
							return err
						}
						if token.ExpiresAt != nil {
							return fmt.Errorf("expires_at is %s on the server, expected none", token.ExpiresAt)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            rNameFull,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"token"},
			},
		},
	})
}

func Test_ReverseProxyToken_RejectsInvalidLifetime(t *testing.T) {
	testE2E(t)
	rName := "pt" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// 0 means "never" to the API, which unset already says; one
				// spelling keeps imports from flipping between the two.
				Config:      testReverseProxyTokenResource(rName, rName, "expires_in = 0"),
				ExpectError: regexp.MustCompile(`expires_in`),
			},
			{
				// One past the int range of 32-bit builds.
				Config:      testReverseProxyTokenResource(rName, rName, "expires_in = 2147483648"),
				ExpectError: regexp.MustCompile(`expires_in`),
			},
		},
	})
}

// testReverseProxyToken returns the listed token with the given ID, revoked or
// not, so callers can tell a revoked token from one that was never created.
func testReverseProxyToken(id string) (*api.ProxyToken, error) {
	tokens, err := testClient().ReverseProxyTokens.List(context.Background())
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(tokens, func(t api.ProxyToken) bool { return t.Id == id })
	if idx < 0 {
		return nil, fmt.Errorf("reverse proxy token %s is not among the %d listed tokens", id, len(tokens))
	}
	return &tokens[idx], nil
}

// testCheckReverseProxyTokenRevoked checks the destroy on the server. The API
// keeps revoked tokens in its list, so gone means revoked, not absent.
func testCheckReverseProxyTokenRevoked(id *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *id == "" {
			return errors.New("the destroy check has no ID to look up; the test never recorded one")
		}
		tokens, err := testClient().ReverseProxyTokens.List(context.Background())
		if err != nil {
			return err
		}
		// Destroy revokes, and the server keeps revoked tokens in the list, so a
		// token missing from it means something deleted it instead.
		idx := slices.IndexFunc(tokens, func(t api.ProxyToken) bool { return t.Id == *id })
		if idx < 0 {
			return fmt.Errorf("reverse proxy token %s is missing from the list after destroy, expected it to be listed as revoked", *id)
		}
		if !tokens[idx].Revoked {
			return fmt.Errorf("reverse proxy token %s is still active on the management server after destroy", *id)
		}
		return nil
	}
}

func testReverseProxyTokenResource(rName, name, extra string) string {
	return fmt.Sprintf(`resource "netbird_reverse_proxy_token" "%s" {
  name = %q
  %s
}
`, rName, name, extra)
}
