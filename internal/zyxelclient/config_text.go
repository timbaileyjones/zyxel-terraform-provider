package zyxelclient

import "strings"

// This file implements narrow, directive-level get/set helpers against the
// switch's plain-text config -- not a general parser for the whole format.
// SPEC.md §5 documents why: the device re-serializes the config on every
// write and silently drops anything it doesn't recognize, so a provider
// resource only needs to reconcile the specific directives it owns, not
// round-trip the file's full structure.

// GetTimesyncServers extracts the NTP server list from a `timesync server
// ...` directive in the given config text. The second return value reports
// whether that directive was present at all, distinguishing "no NTP
// configured" from "NTP configured with an empty server list" (which
// shouldn't happen in practice, but the caller can decide how to handle it).
func GetTimesyncServers(config []byte) ([]string, bool) {
	for _, line := range splitConfigLines(config) {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "timesync server ") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "timesync server "))
			if rest == "" {
				return nil, true
			}
			return strings.Fields(rest), true
		}
	}
	return nil, false
}

// SetTimesyncServers returns a copy of config with its `timesync server
// ...` and `timesync ntp` directives set to reflect the given server list,
// replacing any existing timesync directives in place, or appending them at
// the end if none exist yet.
func SetTimesyncServers(config []byte, servers []string) []byte {
	lines := splitConfigLines(config)
	trailingNewline := len(lines) > 0 && lines[len(lines)-1] == ""
	if trailingNewline {
		lines = lines[:len(lines)-1]
	}

	serverLine := "timesync server " + strings.Join(servers, " ")
	insertedServer := false
	insertedNTP := false

	out := make([]string, 0, len(lines)+2)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "timesync server "):
			if !insertedServer {
				out = append(out, serverLine)
				insertedServer = true
			}
		case trimmed == "timesync ntp":
			if !insertedNTP {
				out = append(out, "timesync ntp")
				insertedNTP = true
			}
		default:
			out = append(out, line)
		}
	}

	if !insertedServer {
		out = append(out, serverLine)
	}
	if !insertedNTP {
		out = append(out, "timesync ntp")
	}

	if trailingNewline {
		out = append(out, "")
	}

	return joinConfigLines(out)
}

// RemoveTimesync returns a copy of config with any `timesync server ...`
// and `timesync ntp` directives removed entirely. Used by zyxel_ntp's
// Delete to revert the switch to its unmanaged/default state, matching
// correct Terraform destroy semantics.
func RemoveTimesync(config []byte) []byte {
	lines := splitConfigLines(config)
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "timesync server ") || trimmed == "timesync ntp" {
			continue
		}
		out = append(out, line)
	}
	return joinConfigLines(out)
}

func splitConfigLines(config []byte) []string {
	return strings.Split(string(config), "\r\n")
}

func joinConfigLines(lines []string) []byte {
	return []byte(strings.Join(lines, "\r\n"))
}
