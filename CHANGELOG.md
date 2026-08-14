# Changelog

## Unreleased

First cut aimed at a Registry listing marked experimental via semver
(`v0.1.0-alpha1`), not via a Registry "beta" badge (there isn't one).

### Added

- Release machinery: GoReleaser, GitHub Actions, `terraform-registry-manifest.json` (protocol 6.0).
- Write safety: per-device lock; refuse uploads that drop VLAN 1, drop `interface vlan 1`, or disable SSH.
- `zyxel_timezone`, `zyxel_hostname`, `zyxel_snmp`, `zyxel_syslog`.
- `zyxel_vlan` — create/name a VLAN with no port membership; VLAN 1 is refused.

### Safety

- Live acceptance tests are not run in CI. They wait for a spare GS1915-8; the closet XMG1915-18EP is production-path.
