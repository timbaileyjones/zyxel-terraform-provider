package zyxelclient

import (
	"strings"
	"testing"
)

// near-default XMG1915-18EP dump from ZYXEL_CLI_OVERVIEW.md §3, as CRLF.
func sampleConfig() []byte {
	const raw = `; Product Name = XMG1915-18EP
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
pwr mode consumption
`
	return []byte(strings.ReplaceAll(raw, "\n", "\r\n"))
}

func TestValidateConfigWrite(t *testing.T) {
	cur := sampleConfig()
	if err := validateConfigWrite(cur, cur); err != nil {
		t.Fatalf("identical config should be allowed: %v", err)
	}
	if err := validateConfigWrite(cur, []byte("too small")); err == nil {
		t.Fatal("expected refusal of tiny payload")
	}

	strippedVLAN1, err := stripLine(cur, "vlan 1")
	if err != nil {
		t.Fatal(err)
	}
	// Removing only the header still leaves inner lines, but hasExactLine("vlan 1") fails.
	if err := validateConfigWrite(cur, strippedVLAN1); err == nil {
		t.Fatal("expected refusal when vlan 1 header is gone")
	}

	noIface, err := stripLine(cur, "interface vlan 1")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateConfigWrite(cur, noIface); err == nil {
		t.Fatal("expected refusal when interface vlan 1 is removed")
	}

	withNoSSH := append(append([]byte{}, cur...), []byte("no service-control ssh\r\n")...)
	if err := validateConfigWrite(cur, withNoSSH); err == nil {
		t.Fatal("expected refusal when SSH would be disabled")
	}
}

func stripLine(config []byte, exact string) ([]byte, error) {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == exact {
			continue
		}
		out = append(out, line)
	}
	return joinPeeled(out, trailing), nil
}

func TestTimezoneRoundTrip(t *testing.T) {
	cfg := SetTimezone(sampleConfig(), -500, true)
	off, ok := GetTimezoneOffset(cfg)
	if !ok || off != -500 {
		t.Fatalf("offset: got %d ok=%v", off, ok)
	}
	if !DaylightSavingEnabled(cfg) {
		t.Fatal("expected DST enabled")
	}
	cfg = SetTimezone(cfg, -400, false)
	if DaylightSavingEnabled(cfg) {
		t.Fatal("expected DST disabled")
	}
	off, _ = GetTimezoneOffset(cfg)
	if off != -400 {
		t.Fatalf("offset after update: %d", off)
	}
	cfg = RemoveTimezone(cfg)
	if _, ok := GetTimezoneOffset(cfg); ok {
		t.Fatal("timezone still present after remove")
	}
}

func TestSNMPRoundTrip(t *testing.T) {
	cfg := sampleConfig()
	if SNMPEnabled(cfg) {
		t.Fatal("sample has no service-control snmp; expected disabled")
	}
	cfg = SetSNMPEnabled(cfg, true)
	if !SNMPEnabled(cfg) {
		t.Fatal("expected enabled")
	}
	if !hasExactLine(cfg, "service-control snmp") {
		t.Fatal("expected positive service-control snmp line")
	}
	cfg = SetSNMPEnabled(cfg, false)
	if SNMPEnabled(cfg) {
		t.Fatal("expected disabled again")
	}
}

func TestSyslogRoundTrip(t *testing.T) {
	want := SyslogConfig{
		Enabled: true,
		Servers: []SyslogServer{{Address: "192.0.2.1", Level: 6}},
	}
	cfg := SetSyslog(sampleConfig(), want)
	got := GetSyslog(cfg)
	if !got.Enabled || len(got.Servers) != 1 || got.Servers[0].Address != "192.0.2.1" || got.Servers[0].Level != 6 {
		t.Fatalf("got %+v", got)
	}
	cfg = RemoveSyslog(cfg)
	got = GetSyslog(cfg)
	if got.Enabled || len(got.Servers) != 0 {
		t.Fatalf("after remove: %+v", got)
	}
}

func TestHostnameRoundTrip(t *testing.T) {
	cfg := SetHostname(sampleConfig(), "closet-xmg1915")
	name, ok := GetHostname(cfg)
	if !ok || name != "closet-xmg1915" {
		t.Fatalf("got %q ok=%v", name, ok)
	}
	cfg = SetHostname(cfg, "studio switch")
	name, _ = GetHostname(cfg)
	if name != "studio switch" {
		t.Fatalf("quoted name: %q", name)
	}
	if !hasExactLine(cfg, `hostname "studio switch"`) {
		t.Fatalf("expected quoted hostname, config:\n%s", cfg)
	}
	cfg = RemoveHostname(cfg)
	if _, ok := GetHostname(cfg); ok {
		t.Fatal("hostname still present")
	}
}

func TestVlanEnsureAndRemove(t *testing.T) {
	cfg := sampleConfig()
	if _, err := EnsureVlan(cfg, 1, "nope"); err != ErrManageVLAN1 {
		t.Fatalf("vlan 1 ensure: %v", err)
	}
	if _, err := RemoveVlan(cfg, 1); err != ErrManageVLAN1 {
		t.Fatalf("vlan 1 remove: %v", err)
	}

	cfg, err := EnsureVlan(cfg, 4090, "tf-lab")
	if err != nil {
		t.Fatal(err)
	}
	v, ok := GetVlan(cfg, 4090)
	if !ok || v.Name != "tf-lab" {
		t.Fatalf("new vlan: %+v ok=%v", v, ok)
	}
	if !hasExactLine(cfg, "vlan 1") {
		t.Fatal("vlan 1 disappeared while adding 4090")
	}
	v1, _ := GetVlan(cfg, 1)
	if v1.Name != "1" || !containsInner(v1, "ip address dhcp-bootp") {
		t.Fatalf("vlan 1 inner lost: %+v", v1)
	}

	cfg, err = EnsureVlan(cfg, 4090, "lab2")
	if err != nil {
		t.Fatal(err)
	}
	v, _ = GetVlan(cfg, 4090)
	if v.Name != "lab2" {
		t.Fatalf("rename: %+v", v)
	}

	cfg, err = RemoveVlan(cfg, 4090)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := GetVlan(cfg, 4090); ok {
		t.Fatal("vlan 4090 still present")
	}
	if err := validateConfigWrite(sampleConfig(), cfg); err != nil {
		t.Fatalf("config after vlan add/remove should still be safe: %v", err)
	}
}

func containsInner(v Vlan, needle string) bool {
	for _, line := range v.Inner {
		if strings.TrimSpace(line) == needle {
			return true
		}
	}
	return false
}

func TestTimesyncStillWorks(t *testing.T) {
	servers, ok := GetTimesyncServers(sampleConfig())
	if !ok || len(servers) != 3 {
		t.Fatalf("sample timesync: %v ok=%v", servers, ok)
	}
	cfg := SetTimesyncServers(sampleConfig(), []string{"time.google.com"})
	servers, _ = GetTimesyncServers(cfg)
	if len(servers) != 1 || servers[0] != "time.google.com" {
		t.Fatalf("set: %v", servers)
	}
}
