// Acceptance tests in this package run against a real switch -- there is no
// mock/fake transport for zyxelclient. They only execute when TF_ACC is set
// (resource.Test's own convention) and the ZYXEL_ACCTEST_* connection
// env vars are present; otherwise each test skips via testAccPreCheck.
//
// Because there is exactly one live device available, tests must not run in
// parallel (no t.Parallel() calls) and TestMain snapshots the device's full
// config before the run and restores it unconditionally afterward, so a
// failed test doesn't leave the switch in a half-configured state.
package provider_test

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/provider"
	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

const acctestDeviceName = "acctest"

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"zyxel": providerserver.NewProtocol6WithError(provider.New("test")()),
}

func TestMain(m *testing.M) {
	os.Exit(runTestMain(m))
}

// runTestMain wraps m.Run() so the restore step is a defer -- and therefore
// still fires if a step above it fails -- rather than living after a call
// that might os.Exit before it runs.
func runTestMain(m *testing.M) int {
	if os.Getenv("TF_ACC") == "" {
		// No live device work is going to happen; nothing to snapshot.
		return m.Run()
	}

	cfg, err := acctestDeviceConfigFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zyxel acceptance tests:", err)
		return 1
	}

	client := zyxelclient.NewClient(cfg)

	snapshot, err := client.GetConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zyxel acceptance tests: failed to snapshot live device config, refusing to run:", err)
		return 1
	}

	defer func() {
		if err := client.PutConfig(snapshot); err != nil {
			fmt.Fprintln(os.Stderr, "zyxel acceptance tests: FAILED TO RESTORE ORIGINAL DEVICE CONFIG:", err)
			fmt.Fprintln(os.Stderr, "the device may be left in a modified state; the pre-test snapshot was:")
			fmt.Fprintln(os.Stderr, string(snapshot))
		}
	}()

	return m.Run()
}

// acctestDeviceConfigFromEnv reads the live-device connection details
// acceptance tests are permitted to use. Deliberately separate from the
// provider's own `device {}` block parsing: this path is used both to build
// HCL for test steps and to talk to the device directly (snapshot/restore,
// CheckDestroy) outside of Terraform entirely.
func acctestDeviceConfigFromEnv() (zyxelclient.DeviceConfig, error) {
	host := os.Getenv("ZYXEL_ACCTEST_HOST")
	username := os.Getenv("ZYXEL_ACCTEST_USERNAME")
	password := os.Getenv("ZYXEL_ACCTEST_PASSWORD")
	if host == "" || username == "" || password == "" {
		return zyxelclient.DeviceConfig{}, fmt.Errorf("ZYXEL_ACCTEST_HOST, ZYXEL_ACCTEST_USERNAME, and ZYXEL_ACCTEST_PASSWORD must all be set to run acceptance tests against the live device")
	}

	var port int64
	if p := os.Getenv("ZYXEL_ACCTEST_PORT"); p != "" {
		parsed, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return zyxelclient.DeviceConfig{}, fmt.Errorf("invalid ZYXEL_ACCTEST_PORT %q: %w", p, err)
		}
		port = parsed
	}

	return zyxelclient.DeviceConfig{
		Name:     acctestDeviceName,
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
	}, nil
}

// testAccPreCheck is called from every acceptance TestCase's PreCheck. It
// only validates that the live-device env vars are present -- TF_ACC itself
// is already enforced by resource.Test.
func testAccPreCheck(t *testing.T) {
	t.Helper()
	if _, err := acctestDeviceConfigFromEnv(); err != nil {
		t.Fatal(err)
	}
}

// testAccProviderConfig returns the `provider "zyxel" {}` block acceptance
// test steps should prepend to their resource config. Assumes
// testAccPreCheck has already validated the env vars are set.
func testAccProviderConfig() string {
	return fmt.Sprintf(`
provider "zyxel" {
  device {
    name     = %q
    host     = %q
    username = %q
    password = %q
  }
}
`, acctestDeviceName, os.Getenv("ZYXEL_ACCTEST_HOST"), os.Getenv("ZYXEL_ACCTEST_USERNAME"), os.Getenv("ZYXEL_ACCTEST_PASSWORD"))
}
