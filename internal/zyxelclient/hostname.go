package zyxelclient

import "strings"

// GetHostname returns the `hostname ...` directive if present. The system
// name shown by `show system-information` can exist even when this line is
// omitted (factory default).
func GetHostname(config []byte) (string, bool) {
	for _, line := range splitConfigLines(config) {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, "hostname ")
		if !ok {
			continue
		}
		return unquote(strings.TrimSpace(rest)), true
	}
	return "", false
}

// SetHostname writes or replaces the hostname directive.
func SetHostname(config []byte, name string) []byte {
	line := "hostname " + quoteIfNeeded(name)
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines)+1)
	wrote := false
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "hostname ") {
			if !wrote {
				out = append(out, line)
				wrote = true
			}
			continue
		}
		out = append(out, l)
	}
	if !wrote {
		out = append(out, line)
	}
	return joinPeeled(out, trailing)
}

// RemoveHostname drops the hostname directive.
func RemoveHostname(config []byte) []byte {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "hostname ") {
			continue
		}
		out = append(out, l)
	}
	return joinPeeled(out, trailing)
}

func quoteIfNeeded(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}
