# Backlog

Local notes on known, deliberately-deferred work. Not a task tracker --
just reminders so these don't get forgotten before / after the first
Registry listing.

## Before the first Registry publish

The Registry has **no beta/experimental badge**. Signals of "not ready":

- Publish `v0.1.0-alpha1` (hyphen prerelease). Terraform will not auto-select
  it unless the user pins that exact version. Do **not** tick GitHub's
  "pre-release" checkbox -- that can stop the Registry webhook from ingesting
  the version. The semver suffix is enough.
- `0.x` itself also means the API may still change.

Remaining publish blockers (need a human in a browser / secrets UI):

- [ ] **Generate a GPG signing key (RSA or DSA, not ECC).**
      ```
      gpg --full-generate-key          # RSA 4096
      gpg --armor --export "you@email"
      gpg --armor --export-secret-keys "you@email"
      ```
      Public key → registry.terraform.io → User Settings → Signing Keys.
      Private key + passphrase → GitHub repo secrets `GPG_PRIVATE_KEY` and
      `PASSPHRASE`.
- [ ] **Sign in to the Terraform Registry** (see below). Do this around the
      first release, not as an afterthought.
- [ ] **Lab switch (GS1915-8)** for live acceptance tests. Physically
      arrived and on the network at 192.168.7.207 (DHCP; confirmed model
      via login page + `show cloud`), but **blocked**: it's an eBay
      purchase that arrived already enrolled in a previous owner's Nebula
      account (`show cloud` reports `Hybrid Mode: Cloud`, connected). In
      Cloud mode the local CLI is locked to read-only `show` commands (no
      `enable`/`configure`) and the web GUI is stripped to
      Basic Setting/Management only -- no way to change the admin
      password or disable NCC discovery locally. Filed a Zyxel support
      ticket 2026-08-27 (eBay purchase/delivery proof + MAC/serial off
      the bottom label) to get it transferred to Tim's own Nebula
      account so it can be removed from that org (Nebula's org-removal
      flow is the only documented way out of Cloud mode, and it
      factory-resets the switch as part of that). Once released:
      log in at the default 192.168.1.1/DHCP-IP with admin/1234, set a
      real password (`configure` / `password <pw>` / `write memory`),
      and only then point ZYXEL_ACCTEST_* at it. Do not TF_ACC against
      the closet XMG1915-18EP (192.168.7.177) -- it is in the path to
      the ISP router.

### Terraform Registry account (bring this up at first release)

Yes -- Tim has to log into [registry.terraform.io](https://registry.terraform.io).
It is **GitHub OAuth** as `timbaileyjones`. There is no separate paid
"Terraform company account" for a public community provider, and no HashiCorp
Cloud / HCP Terraform org is required.

That login is for:

1. **Signing keys** -- paste the ASCII-armored GPG **public** key under
   User Settings → Signing Keys.
2. **Publish → Provider** -- pick the `timbaileyjones/terraform-provider-zyxel`
   repo. The Registry then watches GitHub Releases (it installs a webhook).
3. **OAuth scopes** -- GitHub will ask for access to that repo (read + webhook).
   The GitHub account must be able to administer the repo.

Order that actually works: GitHub secrets + GPG key → cut a signed release
tag (`v0.1.0-alpha1`, and do **not** tick GitHub's "pre-release" checkbox) →
*then* click Publish on the Registry (it needs at least one GitHub Release
to exist). The login itself is free and takes a minute once GitHub OAuth
succeeds.

## After the lab switch arrives

- Confirm GS1915-8 speaks the same SFTP `config` file + `show` CLI as the XMG.
- Run `TF_ACC=1` against the GS1915-8 only.
- One-time reboot-persistence check of an SFTP `config` write (SPEC §5), on
  the lab switch, not the closet switch.

## Later (not needed for an alpha listing)

- Login accounts (may not live in the SFTP `config` file).
- SNMP communities / traps / v3 users.
- Syslog type/facility filters.
- VLAN port membership, tagging, PVID -- easy to isolate a network; only on
  the lab switch, never auto-touch VLAN 1.
- LAG, STP, PoE, QoS, AAA, firmware.
