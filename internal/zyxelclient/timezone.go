package zyxelclient

import (
	"strconv"
	"strings"
)

// GetTimezoneOffset returns the `time timezone <offset>` value (hundreds of
// hours, e.g. -500 is UTC−5) and whether that directive is present. Absent
// means the switch is using its default (UTC / 0).
func GetTimezoneOffset(config []byte) (int, bool) {
	for _, line := range splitConfigLines(config) {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, "time timezone ")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

// DaylightSavingEnabled reports whether `time daylight-saving-time` is set
// (the enable flag, not the start/end-date lines).
func DaylightSavingEnabled(config []byte) bool {
	for _, line := range splitConfigLines(config) {
		if strings.TrimSpace(line) == "time daylight-saving-time" {
			return true
		}
	}
	return false
}

// SetTimezone writes `time timezone <offset>` and the daylight-saving enable
// flag. Start/end dates, if already present, are left alone when enabling
// DST and removed when disabling it.
func SetTimezone(config []byte, offset int, daylightSaving bool) []byte {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	tzLine := "time timezone " + strconv.Itoa(offset)

	out := make([]string, 0, len(lines)+2)
	wroteTZ := false
	wroteDST := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "time timezone "):
			if !wroteTZ {
				out = append(out, tzLine)
				wroteTZ = true
			}
		case trimmed == "time daylight-saving-time":
			if daylightSaving && !wroteDST {
				out = append(out, "time daylight-saving-time")
				wroteDST = true
			}
		case strings.HasPrefix(trimmed, "time daylight-saving-time "):
			if daylightSaving {
				out = append(out, line)
			}
		default:
			out = append(out, line)
		}
	}
	if !wroteTZ {
		out = append(out, tzLine)
	}
	if daylightSaving && !wroteDST {
		out = append(out, "time daylight-saving-time")
	}
	return joinPeeled(out, trailing)
}

// RemoveTimezone strips timezone and daylight-saving directives so destroy
// returns the switch to an unspecified/default clock offset.
func RemoveTimezone(config []byte) []byte {
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "time timezone ") || strings.HasPrefix(trimmed, "time daylight-saving-time") {
			continue
		}
		out = append(out, line)
	}
	return joinPeeled(out, trailing)
}

func peelTrailingNewline(lines []string) ([]string, bool) {
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		return lines[:len(lines)-1], true
	}
	return lines, false
}

func joinPeeled(lines []string, trailing bool) []byte {
	if trailing {
		lines = append(lines, "")
	}
	return joinConfigLines(lines)
}
