# terraform-provider-zyxel

A [Terraform](https://www.terraform.io/) provider for managing Zyxel managed
switches, starting with the **Zyxel XMG1915-18EP** (16-Port 2.5G PoE++
Compliant Managed Network Switch).

## Goal

Enable declarative, version-controlled configuration of Zyxel managed
network switches via Terraform — VLANs, port settings, PoE
allocation, link aggregation, and other switch-level configuration that is
otherwise managed through the device's web UI or CLI.

The initial target device is the XMG1915-18EP, with an eye toward
supporting similar Zyxel managed switch models where the underlying
management API/CLI is compatible or close enough to share provider code.

## Status

Early scaffolding — no released functionality yet.

## Testing

There is no mock/fake transport for the switch -- acceptance tests run
Create/Read/Update/Delete against a real device over SSH/SFTP. Because there
is (at most) one live switch available, tests are not run in parallel, and
the full device config is snapshotted before the run and restored
afterward regardless of pass/fail, so a failed test doesn't leave the
switch in a half-configured state.

Unit tests (no live device required):

```sh
go test ./...
```

Acceptance tests (requires a live, reachable switch and `TF_ACC=1`):

```sh
TF_ACC=1 \
ZYXEL_ACCTEST_HOST=192.168.1.10 \
ZYXEL_ACCTEST_USERNAME=admin \
ZYXEL_ACCTEST_PASSWORD=... \
go test ./internal/provider/... -v
```

Environment variables:

| Variable                | Required | Description                                                                 |
|--------------------------|----------|-------------------------------------------------------------------------------|
| `TF_ACC`                | Yes      | Standard Terraform SDK/framework acceptance-test gate. Any non-empty value (conventionally `1`) enables acceptance tests; if unset, they're skipped rather than failed. |
| `ZYXEL_ACCTEST_HOST`    | Yes      | IP address or hostname of the switch's management interface to test against. |
| `ZYXEL_ACCTEST_USERNAME`| Yes      | Login username for that switch.                                              |
| `ZYXEL_ACCTEST_PASSWORD`| Yes      | Login password for that switch.                                              |
| `ZYXEL_ACCTEST_PORT`    | No       | SSH/SFTP port, if not the default `22`.                                      |

These are intentionally separate from the provider's own `device {}` block
config: they're used both to generate the HCL each test step applies, and to
talk to the switch directly outside of Terraform (config snapshot/restore in
`TestMain`, and `CheckDestroy` verification that a destroyed resource is
actually gone from the device, not just from Terraform state).
