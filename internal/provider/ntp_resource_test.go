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
				// Create, using examples/resources/zyxel_ntp/resource.tf
				// verbatim -- this step is what proves that example works,
				// not just a lookalike of it.
				Config: testAccExampleConfig(t, "resources/zyxel_ntp/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "id", exampleDeviceName),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "device", exampleDeviceName),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.#", "3"),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.0", "0.pool.ntp.org"),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.1", "1.pool.ntp.org"),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.2", "time.google.com"),
				),
			},
			{
				// Import.
				ResourceName:      "zyxel_ntp.closet",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Update. Not sourced from examples/ -- this step exists to
				// exercise update behavior, not to document anything.
				Config: testAccProviderConfig() + `
resource "zyxel_ntp" "closet" {
  device  = "closet_switch"
  servers = ["time.google.com"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.#", "1"),
					resource.TestCheckResourceAttr("zyxel_ntp.closet", "servers.0", "time.google.com"),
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
func testAccCheckNTPDestroy(_ *terraform.State) error {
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
		return fmt.Errorf("zyxel_ntp.closet still has timesync directives on the device after destroy")
	}

	return nil
}
