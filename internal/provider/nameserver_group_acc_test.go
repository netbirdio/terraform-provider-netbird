//go:build e2e

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func Test_NameserverGroup_Create(t *testing.T) {
	testE2E(t)
	rName := "g" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	rNameFull := "netbird_nameserver_group." + rName
	var createdID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testCheckGone(testClient().DNS.GetNameserverGroup, &createdID),
		Steps: []resource.TestStep{
			{
				ResourceName: rName,
				Config:       testNameserverGroupResource(rName, `1.1.1.1`, `53`, fmt.Sprintf("[%q]", e2eGroupAllID())),
				Check: resource.ComposeAggregateTestCheckFunc(
					testRecordID(rNameFull, &createdID),
					resource.TestCheckResourceAttrSet(rNameFull, "id"),
					resource.TestCheckResourceAttr(rNameFull, "name", rName),
					func(s *terraform.State) error {
						gID := s.RootModule().Resources[rNameFull].Primary.Attributes["id"]
						nsGroup, err := testClient().DNS.GetNameserverGroup(context.Background(), gID)
						if err != nil {
							return err
						}
						if nsGroup.Name != rName {
							return fmt.Errorf("NameserverGroup name mismatch, expected %s, found %s on management server", rName, nsGroup.Name)
						}
						if len(nsGroup.Nameservers) != 1 {
							return fmt.Errorf("NameserverGroup Nameservers mismatch, expected 1, found %d", len(nsGroup.Nameservers))
						}
						if nsGroup.Nameservers[0].Ip != `1.1.1.1` {
							return fmt.Errorf("NameserverGroup Nameservers.0.Ip mismatch, expected 1.1.1.1, found %s", nsGroup.Nameservers[0].Ip)
						}
						if nsGroup.Nameservers[0].NsType != `udp` {
							return fmt.Errorf("NameserverGroup Nameservers.0.NsType mismatch, expected udp, found %s", nsGroup.Nameservers[0].NsType)
						}
						if nsGroup.Nameservers[0].Port != 53 {
							return fmt.Errorf("NameserverGroup Nameservers.0.Port mismatch, expected 53, found %d", nsGroup.Nameservers[0].Port)
						}
						if len(nsGroup.Groups) != 1 {
							return fmt.Errorf("NameserverGroup Groups mismatch, expected 1, found %d", len(nsGroup.Groups))
						}
						if nsGroup.Groups[0] != e2eGroupAllID() {
							return fmt.Errorf("NameserverGroup Groups.0 mismatch, expected %s, found %s", e2eGroupAllID(), nsGroup.Groups[0])
						}
						return nil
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

func Test_NameserverGroup_Update(t *testing.T) {
	testE2E(t)
	rName := "g" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	rNameFull := "netbird_nameserver_group." + rName
	var createdID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testCheckGone(testClient().DNS.GetNameserverGroup, &createdID),
		Steps: []resource.TestStep{
			{
				ResourceName: rName,
				Config:       testNameserverGroupResource(rName, `1.1.1.1`, `53`, fmt.Sprintf("[%q]", e2eGroupAllID())),
				Check: resource.ComposeAggregateTestCheckFunc(
					testRecordID(rNameFull, &createdID),
					resource.TestCheckResourceAttrSet(rNameFull, "id"),
				),
			},
			{
				ResourceName: rName,
				Config:       testNameserverGroupResource(rName, `8.8.8.8`, `5353`, fmt.Sprintf("[%q]", e2eGroupNotAllID())),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(rNameFull, "id"),
					func(s *terraform.State) error {
						gID := s.RootModule().Resources[rNameFull].Primary.Attributes["id"]
						nsGroup, err := testClient().DNS.GetNameserverGroup(context.Background(), gID)
						if err != nil {
							return err
						}
						if nsGroup.Name != rName {
							return fmt.Errorf("NameserverGroup name mismatch, expected %s, found %s on management server", rName, nsGroup.Name)
						}
						if len(nsGroup.Nameservers) != 1 {
							return fmt.Errorf("NameserverGroup Nameservers mismatch, expected 1, found %d", len(nsGroup.Nameservers))
						}
						if nsGroup.Nameservers[0].Ip != `8.8.8.8` {
							return fmt.Errorf("NameserverGroup Nameservers.0.Ip mismatch, expected 8.8.8.8, found %s", nsGroup.Nameservers[0].Ip)
						}
						if nsGroup.Nameservers[0].NsType != `udp` {
							return fmt.Errorf("NameserverGroup Nameservers.0.NsType mismatch, expected udp, found %s", nsGroup.Nameservers[0].NsType)
						}
						if nsGroup.Nameservers[0].Port != 5353 {
							return fmt.Errorf("NameserverGroup Nameservers.0.Port mismatch, expected 5353, found %d", nsGroup.Nameservers[0].Port)
						}
						if len(nsGroup.Groups) != 1 {
							return fmt.Errorf("NameserverGroup Groups mismatch, expected 1, found %d", len(nsGroup.Groups))
						}
						if nsGroup.Groups[0] != e2eGroupNotAllID() {
							return fmt.Errorf("NameserverGroup Groups.0 mismatch, expected %s, found %s", e2eGroupNotAllID(), nsGroup.Groups[0])
						}
						return nil
					},
				),
			},
		},
	})
}

// Test_NameserverGroup_MoreThanThreeNameservers covers a list longer than three.
// The server checks the count and no longer caps it, so such a list has to reach
// the server whole, come back in order, and grow in place.
func Test_NameserverGroup_MoreThanThreeNameservers(t *testing.T) {
	testE2E(t)
	rName := "g" + acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	rNameFull := "netbird_nameserver_group." + rName
	groups := fmt.Sprintf("[%q]", e2eGroupAllID())
	four := []string{"10.53.0.1", "10.53.0.2", "10.53.0.3", "10.53.0.4"}
	five := append(slices.Clone(four), "10.53.0.5")
	var createdID string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testEnsureManagementRunning(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testCheckGone(testClient().DNS.GetNameserverGroup, &createdID),
		Steps: []resource.TestStep{
			{
				ResourceName: rName,
				Config:       testNameserverGroupResourceWithServers(rName, four, groups),
				Check: resource.ComposeAggregateTestCheckFunc(
					testRecordID(rNameFull, &createdID),
					resource.TestCheckResourceAttr(rNameFull, "nameservers.#", "4"),
					resource.TestCheckResourceAttr(rNameFull, "nameservers.3.ip", four[3]),
					testCheckNameserverGroupServers(rNameFull, four),
				),
			},
			{
				ResourceName:      rNameFull,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName: rName,
				Config:       testNameserverGroupResourceWithServers(rName, five, groups),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPtr(rNameFull, "id", &createdID),
					resource.TestCheckResourceAttr(rNameFull, "nameservers.#", "5"),
					testCheckNameserverGroupServers(rNameFull, five),
				),
			},
		},
	})
}

// testCheckNameserverGroupServers asserts that the server holds exactly these
// nameserver addresses for the group, in this order.
func testCheckNameserverGroupServers(rNameFull string, want []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		gID := s.RootModule().Resources[rNameFull].Primary.Attributes["id"]
		nsGroup, err := testClient().DNS.GetNameserverGroup(context.Background(), gID)
		if err != nil {
			return fmt.Errorf("get nameserver group %s: %w", gID, err)
		}
		got := make([]string, 0, len(nsGroup.Nameservers))
		for _, ns := range nsGroup.Nameservers {
			got = append(got, ns.Ip)
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("NameserverGroup Nameservers mismatch, expected %v, found %v on management server", want, got)
		}
		return nil
	}
}

// ns_type is always "udp": it is the schema default and the only transport the
// nameserver API accepts today.

func testNameserverGroupResource(rName, ip, port, groups string) string {
	return fmt.Sprintf(`resource "netbird_nameserver_group" "%s" {
	name = "%s"
	nameservers = [
		{
			ip = "%s"
			ns_type = "udp"
			port = %s
		}
	]
	groups = %s
}`, rName, rName, ip, port, groups)
}

func testNameserverGroupResourceWithServers(rName string, ips []string, groups string) string {
	var servers strings.Builder
	for _, ip := range ips {
		fmt.Fprintf(&servers, `
		{
			ip = %q
			ns_type = "udp"
			port = 53
		},`, ip)
	}
	return fmt.Sprintf(`resource "netbird_nameserver_group" "%s" {
	name = "%s"
	nameservers = [%s
	]
	groups = %s
}`, rName, rName, servers.String(), groups)
}
