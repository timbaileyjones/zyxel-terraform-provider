package zyxelclient

import "strings"

// SNMPEnabled reports whether SNMP management is allowed. `no service-control
// snmp` is the disable form; a positive `service-control snmp` line or the
// absence of either is treated as enabled.
func SNMPEnabled(config []byte) bool {
	for _, line := range splitConfigLines(config) {
		switch strings.TrimSpace(line) {
		case "no service-control snmp":
			return false
		case "service-control snmp":
			return true
		}
	}
	return true
}

// SetSNMPEnabled reconciles the service-control snmp directive.
func SetSNMPEnabled(config []byte, enabled bool) []byte {
	want := "service-control snmp"
	if !enabled {
		want = "no service-control snmp"
	}
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines)+1)
	wrote := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "service-control snmp" || trimmed == "no service-control snmp" {
			if !wrote {
				out = append(out, want)
				wrote = true
			}
			continue
		}
		out = append(out, line)
	}
	if !wrote {
		out = append(out, want)
	}
	return joinPeeled(out, trailing)
}
