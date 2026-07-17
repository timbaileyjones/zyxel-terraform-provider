# SPEC.md — Zyxel Terraform Provider

## 1. Overview

`zyxel-terraform-provider` is a Terraform provider for the Zyxel XMG1915-18EP
(16-port 2.5G PoE++ managed switch) and firmware-family relatives (confirmed
against the XMG1915-10EP's manual and a live 18EP's `show version` output —
both report the same `V4.80(ACGQ.3)`-style ZyNOS versioning).

**Status: pre-code, spec phase.** No Go code, provider scaffolding, or
`go.mod` exists yet. This document exists to record the architecture decision
and v1 feature scope before implementation starts, based on hands-on
reconnaissance against a live device (see `ZYXEL_CLI_OVERVIEW.md` for the full
technical detail behind the summary below).

## 2. Architecture decision

**The provider will read and write device configuration via SFTP (port 22),
against the switch's `config` file — a plain-text, IOS-style declarative
config format — using SSH `show` commands as a read-only diagnostic/
connectivity-check path. Plain FTP is a documented fallback only.**

This was decided only after directly probing a live device, because the
manual alone doesn't answer how a Terraform provider would actually mutate
configuration. Three options were considered:

- **Browser/Web-GUI scripting (HTTP form automation)** — rejected as a
  primary approach; fragile across firmware versions and the least-preferred
  option going in.
- **SNMP** — the device supports SNMP v2c/v3 with configurable traps/users,
  but coverage for the kinds of settings a provider needs (VLANs, PoE detail,
  etc.) is typically partial on devices like this, and it was the
  middle-preferred option.
- **SSH CLI** — turned out to be a dead end for writes: the interactive CLI
  at the highest privilege level (14) is **read-only/diagnostic only** (no
  `configure` verb, no per-feature setters — see `ZYXEL_CLI_OVERVIEW.md` §1
  for the full command inventory that confirms this).

The actual answer came from a different angle: `show config <1|2>` over that
same read-only SSH session dumps the switch's **entire saved configuration as
plain, human-readable, declarative text** (VLAN blocks, `timesync ...`,
`pwr mode ...`, etc. — see `ZYXEL_CLI_OVERVIEW.md` §3 for real samples). That
same file is exposed for **full read+write** over two file-transfer channels:

- **FTP (port 21)** — works, but is active-mode only (the device rejects
  `PASV`/`EPSV`), which means dealing with NAT/local-IP correctness for the
  data connection.
- **SFTP (port 22)** — the same sshd that hosts the diagnostic CLI also runs
  a standard `sftp-server` subsystem, independent of the restricted
  interactive shell. It served byte-identical file content to FTP in
  testing, with clean success/failure signaling and no active-mode
  complications.

**SFTP wins**: it satisfies "CLI/SSH/API preferred over browser scripting"
(the stated top preference) since it's an SSH subsystem using the same port
and credentials as the diagnostic CLI, while giving full read/write access to
a real declarative config format — which maps naturally onto Terraform's
plan/apply model (read current state as text, compute desired text, write it
back). It beats plain FTP by being encrypted and avoiding the active-mode/NAT
handling entirely.

Planned implementation approach: Go's `golang.org/x/crypto/ssh` +
`pkg/sftp` libraries (no shelling out to `sftp`/`ftp`/`scp` binaries), plus an
SSH exec-channel client for `show` commands used as read-only diagnostics and
connectivity checks — not as a config-write path.

See `ZYXEL_CLI_OVERVIEW.md` for the full command inventory, file inventory,
and config syntax samples backing this decision.

## 3. Full feature catalog

Complete inventory of the device's configurable functionality, from the
408-page End-User's Guide (`assets/XMG1915-10EP_V4.80_Ed1.pdf`, local-only —
see §6), organized by manual chapter grouping. This scopes what a mature
version of this provider could eventually cover; §4 below defines what v1
actually covers.

**System / Management**: management mode (standalone vs. Nebula cloud),
login accounts (admin + up to 4 users, privilege levels 0/3/13/14), General
Setup (system name, location, contact, NTP, timezone, DST), Hardware Monitor
(fan control / SFP detect), Switch Setup (VLAN type, MAC/ARP aging time),
Syslog, Time Range (schedules), SNMP (v2c/v3, communities, trap destinations,
SNMPv3 users, trap groups).

**IP / Networking**: IPv4 setup (gateway, DNS, multiple IP interfaces), full
IPv6 stack (interfaces, link-local/global addresses, neighbor & router
discovery, prefixes, DHCPv6 client), ARP (per-port learning mode, static
entries), DHCP Relay v4 (Option 82 profiles, smart relay, per-VLAN relay) and
v6, Static Routing (IPv4 + IPv6).

**Port / Interface**: Port Setup (speed/duplex, flow control, 802.1p
priority, media type), Green Ethernet (EEE / auto power-down), Link
Aggregation (static trunks + LACP), LLDP (+ LLDP-MED network policy &
location), **PoE** (global mode, per-port priority/power-up mode/max power,
time-range scheduling).

**VLAN**: Static VLAN (802.1Q, per-port control, tx tagging), VLAN Port
Setup (PVID, ingress check, frame type, isolation), GVRP, Port-Based VLAN
(alternate mode), Voice VLAN + OUI list, MAC-based VLAN, Vendor-ID-based
VLAN.

**Switching**: Loop Guard, Port Mirroring, IGMP Snooping (+ per-VLAN),
Static Multicast Forwarding, QoS (DiffServ/DSCP mapping, Queuing Method
SPQ/WFQ/WRR, Priority Queue mapping, Bandwidth Control rate limiting),
Spanning Tree (RSTP + MSTP/MSTI), Static MAC Filtering, Static MAC
Forwarding.

**Security**: AAA/RADIUS, Access Control (per-service enable/disable,
trusted-host remote management, account security/password encryption),
Storm Control, CPU Protection, Errdisable detect/recovery, DHCP Snooping,
Port Security (MAC learning limits, MAC freeze).

**Maintenance**: Certificates (HTTPS), Cluster Management, config
backup/restore/erase/save/clone, Diagnostics (ping, traceroute, cable test),
Firmware upgrade (dual image — matches the `ras-0`/`ras-1` slots seen over
FTP/SFTP, see `ZYXEL_CLI_OVERVIEW.md` §2), Reboot, Tech-support log export.

**Notable gap**: there is no dedicated ACL/Classifier/policy-rule chapter in
the manual. Packet filtering is limited to Static MAC Filtering, storm
control, and CPU protection rate limits — this is a lighter L2+ switch, not a
full L3 ACL device. Provider scope should not assume general ACL support
exists.

## 4. v1 scope

**In scope for v1** — "System/admin basics":

- General Setup: system name, NTP, timezone
- Login accounts (admin + additional users)
- SNMP (service enable/communities/traps)
- Syslog

**Explicitly deferred** to later releases: Core L2 (VLAN, Link
Aggregation/LACP, Spanning Tree, Port Setup), PoE management, QoS, Security
(AAA, DHCP Snooping, Port Security, Storm Control, etc.), Multicast, and
Maintenance/firmware features.

This scope was chosen deliberately narrow for a first release, prioritizing
day-1 device bring-up settings over the switch's headline L2/PoE
capabilities, which will follow in a later release once the config
read/write/apply plumbing is proven out on simpler settings.

**Evidence this scope is achievable with the chosen architecture:** both
`timesync server`/`timesync ntp` (NTP) and `no service-control snmp` (SNMP)
appear as plain, directly-editable stanzas in a live `show config 1` dump
(see `ZYXEL_CLI_OVERVIEW.md` §3) — confirming these v1 items are genuine
config-file text, reachable via the SFTP read/write path.

**Open item**: system name did *not* appear in that same config dump, despite
`show system-information` reporting one — likely omitted when left at its
default value, or controlled by a directive not yet identified. Login
accounts also don't appear in the dump. Both need to be resolved via the
reverse-engineering method in `ZYXEL_CLI_OVERVIEW.md` §4 before those two v1
items can be implemented; this is a known open question, not a blocker for
writing this spec.

## 5. Open questions / not yet validated

- **An actual write to `config` (via SFTP `Put`) has not been attempted
  against the live device.** All reconnaissance so far was deliberately
  read-only. This should be the very first implementation task, done
  carefully:
  1. Back up the current `config` file (already have copies from the
     reconnaissance session).
  2. Make one trivial, reversible change (e.g. append a no-op-safe
     directive, or change something with a low blast radius) via SFTP
     `Put`.
  3. Confirm the change took effect via `show config` over SSH, via the Web
     GUI, and after a reboot (to confirm it wasn't just an in-memory/
     staging artifact).
  4. Revert to the backed-up original.
  This validates the write path and the persistence model before any
  provider code depends on it.
- System name and login-account config-file mapping are unresolved (§4).
- The exact config grammar's edge cases (quoting, block nesting, directive
  ordering/idempotency on write) are not yet understood beyond the samples
  captured — `assets/CLI_REFERENCE.pdf` (local-only, support-only CLI
  reference obtained outside official channels) is expected to help here but
  hasn't been cross-referenced yet.

## 6. Lab device access

See the local signals file for lab device connection details (IP,
credentials). Deliberately not recorded in this repo.
