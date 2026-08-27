# terraform-provider-zyxel

A [Terraform](https://www.terraform.io/) provider for managing Zyxel 1915-series
switches over SSH/SFTP, starting with the **XMG1915-18EP**.

This is **experimental**. There is no Registry "beta" badge; the first published
version will be a `0.x` / `-alpha` semver so Terraform will not auto-select it
unless you pin the version. Do not point it at a switch that sits in the path
to your ISP router -- a spare lab device (GS1915-8) is available for that.

## What it manages today

| Resource / data source | What it does | Notes |
|---|---|---|
| `zyxel_ntp` | NTP servers (`timesync`) | Proven against a live XMG1915 |
| `zyxel_timezone` | UTC offset + DST enable | Unit-tested; live apply waits for lab switch |
| `zyxel_hostname` | `hostname` directive | May be omitted from `config` at factory default |
| `zyxel_snmp` | Enable/disable SNMP management | Not communities/traps |
| `zyxel_syslog` | Enable + remote servers | Not type/facility filters |
| `zyxel_vlan` | Create/name a VLAN with **no ports** | VLAN 1 is refused; no PVID/port assignment |
| `zyxel_system_info` | `show system-information` | Read-only |

Writes go to the switch's plain-text `config` file over SFTP. The client
refuses uploads that would drop VLAN 1, drop `interface vlan 1`, or disable
SSH.

## Example

```terraform
terraform {
  required_providers {
    zyxel = {
      source  = "timbaileyjones/zyxel"
      version = "0.1.0-alpha1" # pin a prerelease; do not use `>=`
    }
  }
}

provider "zyxel" {
  device {
    name     = "closet_switch"
    host     = "192.168.7.177"
    username = "admin"
    password = var.closet_switch_password
  }
}
```

`192.168.7.177` is this lab's XMG1915-18EP. The `192.168.1.10` in `examples/`
is a fake placeholder, not the live device.

## Testing

There is no mock transport. Acceptance tests (`TF_ACC=1`) talk to a real switch,
are not parallel, and snapshot/restore the full config around the run.

**Do not run acceptance tests against a production-path switch.** Use the
GS1915-8 lab device (DHCP-assigned; check its current lease before running
acceptance tests, since it isn't pinned to a static IP).

Unit tests (no live device):

```sh
go test ./...
```

Acceptance tests (lab switch only):

```sh
TF_ACC=1 \
ZYXEL_ACCTEST_HOST=192.168.x.x \
ZYXEL_ACCTEST_USERNAME=admin \
ZYXEL_ACCTEST_PASSWORD=... \
go test ./internal/provider/... -v
```

| Variable | Required | Description |
|---|---|---|
| `TF_ACC` | Yes | Enables acceptance tests. |
| `ZYXEL_ACCTEST_HOST` | Yes | Lab switch management IP. |
| `ZYXEL_ACCTEST_USERNAME` | Yes | Login username. |
| `ZYXEL_ACCTEST_PASSWORD` | Yes | Login password. |
| `ZYXEL_ACCTEST_PORT` | No | SSH/SFTP port, default 22. |

## Releasing

Push a tag such as `v0.1.0-alpha1`. GitHub Actions + GoReleaser build, sign, and
attach the Registry artifacts. You must first create an RSA/DSA GPG key, upload
the public key to registry.terraform.io, and set `GPG_PRIVATE_KEY` + `PASSPHRASE`
as GitHub Actions secrets. See `BACKLOG.md`.
