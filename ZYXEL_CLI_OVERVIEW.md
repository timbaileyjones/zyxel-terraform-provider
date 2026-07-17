# Zyxel XMG1915 Management Surface — Reference

Technical reference for the XMG1915-18EP's remote management surface, captured by
probing a live device. Kept separate from `SPEC.md` so that file can stay a
scoping/decision document while this one is the detail to consult while
implementing each provider feature.

Lab device connection details (IP, credentials) are **not** recorded here — see
the local signals file for that.

## 1. SSH CLI command inventory

Port 22 exposes an interactive CLI reachable as the `admin` user at the maximum
privilege level (14). This CLI is **read-only/diagnostic only** — there is no
`configure` verb and no per-feature setter commands (`vlan`, `port`, etc. were
tried directly and rejected as invalid).

Top-level command list (`?` at the prompt):

```
boot                      Perform a cold start
cable-diagnostics         Execute cable diagnostics
clear                     Clear functions
disable                   Turn off privileged commands
erase                     Reset system configuration
exit                      Exit from the EXEC
igmp-flush                Flush Igmp snooping table
import                    Import functions
logout                    Exit from the EXEC
mac-flush                 Flush MAC address table
ping                      Exec ping
ping6                     Exec ping6
release                   Release functions
reload                    Perform a warm start
renew                     Renew Setting
reset                     Reset functions
restart                   Reset functions
show                      Show system information
test                      Perform testing function.
traceroute                Exec traceroute
traceroute6                Exec IPv6 traceroute
```

`import ?` offers only `certificates` (no general config import over the CLI).

`show ?` is extensive and mirrors the manual's feature set closely — useful
subcommands found during probing include (non-exhaustive):

```
aaa, alarm-status, arp, client, cloud, cloud-cert, cluster, config,
cpu-protection, cpu-utilization, custom-default, dhcp, diffserv, errdisable,
green-ethernet, hardware-monitor, https, igmp-snooping, interfaces, ip, ipv6,
lacp, lldp, logging, logins, loopguard, mac, mac-aging-time, mac-based-vlan,
mac-count, memory, mirror, mstp, multi-login, multicast, port-security,
privilege, pwr, radius-accounting, radius-server, remote-management, rmon,
running-config (invalid — see below), service-control, snmp-server,
spanning-tree, ssh, system-information, tech-support, time, time-range,
timesync, trunk, vendor-id-based-vlan, version, vlan, vlan1q, voice-vlan
```

Notes on specific `show` subcommands actually exercised:

- `show privilege` → `Current privilege level : 14`
- `show version` → `Current ZyNOS version : V4.80(ACGQ.3) | <date>` plus both
  firmware image versions (Image 1 / Image 2).
- `show system-information` → model, system name, uptime, MAC, bootbase
  version, firmware version, hardware version, boot/current config image
  number, serial number.
- `show config <1|2>` → **dumps the full saved configuration as plain text**,
  in a declarative, IOS-style command grammar. See §3 below. This is the key
  discovery: the config engine's real syntax is fully visible via `show`, even
  though the interactive shell won't accept that same syntax back in.
- `show running-config` — **invalid**; that exact keyword is not implemented.
  Use `show config <1|2>` instead.
- `configure` and bare `vlan` — both **invalid** at the top level. Confirms
  there is no interactive configuration mode over this SSH session.

The CLI's pager (`-- more --`) must be handled (send a space to continue) when
scripting against it — commands sent while the pager is mid-page get merged
with the pager's continuation and corrupt the next command.

The device's SSH daemon is an old embedded build (`OpenSSH_3.9p1` per its
banner) but negotiates fine with modern OpenSSH clients — no special
KexAlgorithms/HostKeyAlgorithms/Ciphers overrides were needed.

## 2. File inventory over FTP / SFTP

Both plain FTP (port 21) and SFTP (an `sftp-server` subsystem on port 22, the
same sshd as the diagnostic CLI above) expose an **identical** flat file
listing, authenticated with the same `admin` credentials:

| File             | Permissions  | Size (allocated) | Purpose                                    |
|------------------|--------------|-------------------|---------------------------------------------|
| `ras-0`          | `--w--w--w-` | 5,867,624 bytes   | Firmware image slot 1 (write-only)          |
| `ras-1`          | `--w--w--w-` | 5,867,624 bytes   | Firmware image slot 2 (write-only)          |
| `config`         | `-rw-rw-rw-`| 33,554,432 bytes  | **Active running config — read + write**    |
| `config1`        | `-r--r--r--`| 33,554,432 bytes  | Saved config slot 1 (read-only via FTP/SFTP)|
| `config2`        | `-r--r--r--`| 33,554,432 bytes  | Saved config slot 2 (read-only via FTP/SFTP)|
| `custom-default` | `-r--r--r--`| 33,554,432 bytes  | Custom default config (read-only)           |
| `https-cert`     | `--w--w--w-`| 33,554,432 bytes  | HTTPS certificate upload slot (write-only)  |

The 32MB "size" on every config-related file is the allocated flash-partition
size, not actual content length — the live device's actual `config` content
was 1,366 bytes.

`config` downloaded via FTP and via SFTP were **diffed and are byte-identical**
— both are plain ASCII text with CRLF line endings, and the content matches
`show config 1` over SSH exactly.

**Transport quirks observed:**

- **FTP is active-mode only.** The device rejects both `PASV` and `EPSV` with
  `500 Unknown command`. A client must force active mode (`PORT`/`EPRT`) and
  must supply its own actual routable local IP address — using the wrong
  local IP (e.g. a different NIC's address) causes `425 Data connection
  reset`, not a clear authentication-style error, which makes this failure
  mode easy to misdiagnose.
- **SFTP works cleanly**: standard `sftp-server` subsystem, clean exit codes,
  no active/passive-mode concept to worry about (it's a single encrypted
  channel over the existing SSH connection).
- **`scp` also works for reading `config`**, and produced byte-identical
  content in testing, but the device resets the SSH connection abruptly at
  session teardown. This makes the `scp` client report a **non-zero exit
  code even on a fully successful transfer**. Any code path using `scp` must
  verify success by content/checksum, never by trusting the exit code.

**Recommendation: use SFTP as the primary read/write channel for `config`.**
It is encrypted, uses the same port/credentials as the diagnostic CLI, has no
active-mode/NAT complications, and gives clean success/failure signaling
(unlike `scp`). Plain FTP is a documented fallback only.

**Not yet validated**: an actual **write** to `config` (via SFTP `Put` or FTP
`STOR`) has not been attempted against the live device. This is intentional —
it was out of scope for reconnaissance. See `SPEC.md`'s "Open questions"
section for the safe procedure to validate this as a first implementation
step (back up first, make a trivial/reversible change, confirm, revert).

## 3. Plain-text config syntax samples

Captured via `show config 1` (identical to the `config` file's content) on a
lab device with a near-default configuration. This is the real declarative
grammar the switch's config engine speaks:

```
; Product Name = XMG1915-18EP
; Firmware Version = V4.80(ACGQ.3) | <date>
; SysConf Engine Version = 1.2
; Config last updated = <timestamp>
no service-control snmp
vlan 1
  name 1
  normal ""
  fixed 1-18
  forbidden ""
  untagged 1-18
  ip address dhcp-bootp
exit
interface vlan 1
  ipv6
  ipv6 address dhcp client ia-na
exit
timesync server 0.pool.ntp.org 1.pool.ntp.org time.google.com
timesync ntp
rmon statistics etherstats 1 port-channel 1
rmon statistics etherstats 2 port-channel 2
... (one rmon statistics line per port, 1-18)
pwr mode consumption
```

Observations relevant to v1 scope:

- `timesync server ...` / `timesync ntp` is the NTP configuration stanza —
  directly maps to the v1 "NTP" scope item.
- `no service-control snmp` shows SNMP service-control state as a plain
  negatable directive — directly maps to the v1 "SNMP" scope item.
- **System name is not present in this dump** even though `show
  system-information` reports a system name — it's either omitted when left
  at its default value, or controlled by a directive not yet identified.
  This is an open reverse-engineering item (see §4), not resolved here.
- Login accounts do not appear in this dump either (plausibly omitted for
  security, or stored/managed outside this config file entirely) — another
  open item for when that v1 feature is implemented.
- The syntax is IOS-adjacent (`<verb> <args>` / `exit`-delimited blocks) but
  has device-specific quirks (e.g. quoted-empty-string fields like `normal
  ""`) that need to be handled carefully by any parser/generator, not assumed
  to be a generic "Cisco-like" grammar.

## 4. Reverse-engineering plan for individual features

For each v1 (and later) feature, the mapping to establish is:

**Web GUI setting name** ↔ **config-file stanza / directive** ↔ **`show`
command output** (where one exists for that feature).

Method:

1. Change the setting via the Web GUI (or note it's already at a known
   value).
2. Pull `config` (via SFTP) and diff against the prior pull to isolate the
   exact stanza/directive that changed.
3. Cross-reference `assets/CLI_REFERENCE.pdf` (local-only, support-only CLI
   reference — see `SPEC.md` for why it's not committed) for the formal
   command grammar/options for that directive, since the End-User's Guide
   documents GUI fields, not the underlying command syntax.
4. Record the confirmed mapping back into this file, in a per-feature
   subsection, as each v1 feature is implemented.

No per-feature mappings beyond NTP and SNMP (§3 above) have been confirmed
yet — this section is a living reference to be filled in during
implementation, not a complete catalog today.
