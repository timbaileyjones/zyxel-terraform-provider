package zyxelclient

import (
	"fmt"
	"strconv"
	"strings"
)

// SyslogServer is one `syslog server <addr> level <n> [udp <port>]` entry.
type SyslogServer struct {
	Address string
	Level   int
	Port    int // 0 means omit (device default 514)
}

// SyslogConfig is the singleton syslog stanza: the enable flag plus zero or
// more servers.
type SyslogConfig struct {
	Enabled bool
	Servers []SyslogServer
}

// GetSyslog parses syslog enable/server directives. Type/facility lines are
// preserved by SetSyslog and ignored here.
func GetSyslog(config []byte) SyslogConfig {
	var cfg SyslogConfig
	for _, line := range splitConfigLines(config) {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "syslog":
			cfg.Enabled = true
		case trimmed == "no syslog":
			cfg.Enabled = false
		case strings.HasPrefix(trimmed, "syslog server "):
			if srv, ok := parseSyslogServer(trimmed); ok {
				cfg.Servers = append(cfg.Servers, srv)
			}
		}
	}
	return cfg
}

func parseSyslogServer(line string) (SyslogServer, bool) {
	// syslog server <addr> level <n> [udp <port>] [inactive]
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "syslog" || fields[1] != "server" {
		return SyslogServer{}, false
	}
	srv := SyslogServer{Address: fields[2], Level: 7}
	for i := 3; i < len(fields); i++ {
		switch fields[i] {
		case "level":
			if i+1 >= len(fields) {
				return SyslogServer{}, false
			}
			n, err := strconv.Atoi(fields[i+1])
			if err != nil {
				return SyslogServer{}, false
			}
			srv.Level = n
			i++
		case "udp":
			if i+1 >= len(fields) {
				return SyslogServer{}, false
			}
			n, err := strconv.Atoi(fields[i+1])
			if err != nil {
				return SyslogServer{}, false
			}
			srv.Port = n
			i++
		case "inactive":
			// Still recorded as a server; the resource treats inactive as
			// "present but not sending". Callers that care can filter.
		}
	}
	return srv, true
}

func (s SyslogServer) line() string {
	out := fmt.Sprintf("syslog server %s level %d", s.Address, s.Level)
	if s.Port != 0 && s.Port != 514 {
		out += fmt.Sprintf(" udp %d", s.Port)
	}
	return out
}

// SetSyslog replaces the enable flag and server list, leaving syslog type /
// facility lines untouched.
func SetSyslog(config []byte, cfg SyslogConfig) []byte {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines)+len(cfg.Servers)+1)
	wroteEnable := false
	wroteServers := false
	enableLine := "no syslog"
	if cfg.Enabled {
		enableLine = "syslog"
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "syslog" || trimmed == "no syslog":
			if !wroteEnable {
				out = append(out, enableLine)
				wroteEnable = true
			}
		case strings.HasPrefix(trimmed, "syslog server "):
			if !wroteServers {
				for _, srv := range cfg.Servers {
					out = append(out, srv.line())
				}
				wroteServers = true
			}
		default:
			out = append(out, line)
		}
	}
	if !wroteEnable {
		out = append(out, enableLine)
	}
	if !wroteServers {
		for _, srv := range cfg.Servers {
			out = append(out, srv.line())
		}
	}
	return joinPeeled(out, trailing)
}

// RemoveSyslog strips enable and server directives (not type/facility).
func RemoveSyslog(config []byte) []byte {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "syslog" || trimmed == "no syslog" || strings.HasPrefix(trimmed, "syslog server ") {
			continue
		}
		out = append(out, line)
	}
	return joinPeeled(out, trailing)
}
