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
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/timbaileyjones/terraform-provider-zyxel/internal/provider"
	"github.com/timbaileyjones/terraform-provider-zyxel/internal/zyxelclient"
)

// exampleDeviceName matches the device name used throughout examples/ (see
// examples/provider/provider.tf). Acceptance tests configure their test
// provider with a device of this name specifically so that
// testAccExampleConfig can feed examples/**/*.tf into a test step verbatim
// -- the documented example and the tested example are the same file.
const exampleDeviceName = "closet_switch"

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
		Name:     exampleDeviceName,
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
`, exampleDeviceName, os.Getenv("ZYXEL_ACCTEST_HOST"), os.Getenv("ZYXEL_ACCTEST_USERNAME"), os.Getenv("ZYXEL_ACCTEST_PASSWORD"))
}

// testAccExampleConfig reads a .tf file straight out of examples/ (the same
// files tfplugindocs renders into the "Example Usage" section of the
// generated docs) and returns it as the HCL body for a test step, prefixed
// with testAccProviderConfig(). This is deliberate: it means an acceptance
// test step is proof the documented example actually works, and any future
// edit to an example that breaks compatibility fails a test instead of
// silently going stale in docs/. relPath is relative to the examples/
// directory, e.g. "resources/zyxel_ntp/resource.tf".
func testAccExampleConfig(t *testing.T, relPath string) string {
	t.Helper()

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("testAccExampleConfig: unable to determine caller for locating examples/")
	}
	// This file lives in internal/provider/; examples/ is two levels up, at
	// the repo root.
	examplesDir := filepath.Join(filepath.Dir(thisFile), "..", "..", "examples")

	data, err := os.ReadFile(filepath.Join(examplesDir, relPath)) //nolint:gosec // relPath is always a hardcoded literal from test call sites, never external input
	if err != nil {
		t.Fatalf("testAccExampleConfig: reading examples/%s: %v", relPath, err)
	}

	return testAccProviderConfig() + string(data)
}
