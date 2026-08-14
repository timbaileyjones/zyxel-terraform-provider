package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

func TestAccTimezoneResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckTimezoneDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccExampleConfig(t, "resources/zyxel_timezone/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_timezone.closet", "offset", "-500"),
					resource.TestCheckResourceAttr("zyxel_timezone.closet", "daylight_saving", "true"),
				),
			},
			{
				ResourceName:      "zyxel_timezone.closet",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckTimezoneDestroy(_ *terraform.State) error {
	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		return err
	}
	client := zyxelclient.NewClient(cfg)
	config, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("reading live device config to verify destroy: %w", err)
	}
	if _, present := zyxelclient.GetTimezoneOffset(config); present {
		return fmt.Errorf("timezone directive still present after destroy")
	}
	return nil
}

func TestAccHostnameResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckHostnameDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccExampleConfig(t, "resources/zyxel_hostname/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_hostname.closet", "name", "closet-xmg1915"),
				),
			},
		},
	})
}

func testAccCheckHostnameDestroy(_ *terraform.State) error {
	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		return err
	}
	client := zyxelclient.NewClient(cfg)
	config, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("reading live device config to verify destroy: %w", err)
	}
	if _, present := zyxelclient.GetHostname(config); present {
		return fmt.Errorf("hostname directive still present after destroy")
	}
	return nil
}

func TestAccSNMPResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccExampleConfig(t, "resources/zyxel_snmp/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_snmp.closet", "enabled", "false"),
				),
			},
		},
	})
}

func TestAccSyslogResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckSyslogDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccExampleConfig(t, "resources/zyxel_syslog/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_syslog.closet", "enabled", "true"),
					resource.TestCheckResourceAttr("zyxel_syslog.closet", "server.0.address", "192.0.2.1"),
					resource.TestCheckResourceAttr("zyxel_syslog.closet", "server.0.level", "6"),
				),
			},
		},
	})
}

func testAccCheckSyslogDestroy(_ *terraform.State) error {
	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		return err
	}
	client := zyxelclient.NewClient(cfg)
	config, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("reading live device config to verify destroy: %w", err)
	}
	got := zyxelclient.GetSyslog(config)
	if got.Enabled || len(got.Servers) > 0 {
		return fmt.Errorf("syslog still present after destroy: %+v", got)
	}
	return nil
}

func TestAccVLANResource_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckVLANDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccExampleConfig(t, "resources/zyxel_vlan/resource.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zyxel_vlan.lab", "vlan_id", "4090"),
					resource.TestCheckResourceAttr("zyxel_vlan.lab", "name", "tf-lab"),
				),
			},
			{
				ResourceName:      "zyxel_vlan.lab",
				ImportState:       true,
				ImportStateId:     exampleDeviceName + ":4090",
				ImportStateVerify: true,
			},
		},
	})
}

func testAccCheckVLANDestroy(_ *terraform.State) error {
	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		return err
	}
	client := zyxelclient.NewClient(cfg)
	config, err := client.GetConfig()
	if err != nil {
		return fmt.Errorf("reading live device config to verify destroy: %w", err)
	}
	if _, ok := zyxelclient.GetVlan(config, 4090); ok {
		return fmt.Errorf("vlan 4090 still present after destroy")
	}
	if _, ok := zyxelclient.GetVlan(config, 1); !ok {
		return fmt.Errorf("vlan 1 missing after vlan test; management VLAN must never be removed")
	}
	return nil
}
