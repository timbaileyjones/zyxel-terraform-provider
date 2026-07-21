package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

func TestAccNTPResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckNTPDestroy,
		Steps: []resource.TestStep{
			{
				// Create.
				Config: testAccProviderConfig() + `
resource "zyxel_ntp" "test" {
  device  = "acctest"
  servers = ["0.pool.ntp.org", "1.pool.ntp.org"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_ntp.test", "id", "acctest"),
					resource.TestCheckResourceAttr("zyxel_ntp.test", "device", "acctest"),
					resource.TestCheckResourceAttr("zyxel_ntp.test", "servers.#", "2"),
					resource.TestCheckResourceAttr("zyxel_ntp.test", "servers.0", "0.pool.ntp.org"),
					resource.TestCheckResourceAttr("zyxel_ntp.test", "servers.1", "1.pool.ntp.org"),
				),
			},
			{
				// Import.
				ResourceName:      "zyxel_ntp.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Update.
				Config: testAccProviderConfig() + `
resource "zyxel_ntp" "test" {
  device  = "acctest"
  servers = ["time.google.com"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_ntp.test", "servers.#", "1"),
					resource.TestCheckResourceAttr("zyxel_ntp.test", "servers.0", "time.google.com"),
				),
			},
			// Destroy happens implicitly at the end of the test case;
			// CheckDestroy above verifies it against the live device.
		},
	})
}

// testAccCheckNTPDestroy talks to the live device directly (bypassing
// Terraform, whose provider instance is already torn down by this point) to
// confirm the timesync directive is actually gone, not just absent from
// state.
func testAccCheckNTPDestroy(s *terraform.State) error {
	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		return err
	}

	client := zyxelclient.NewClient(cfg)
	config, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("reading live device config to verify destroy: %w", err)
	}

	if _, present := zyxelclient.GetTimesyncServers(config); present {
		return fmt.Errorf("zyxel_ntp.test still has timesync directives on the device after destroy")
	}

	return nil
}
