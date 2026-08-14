package zyxelclient

import (
	"strconv"
	"strings"
)

const managementVLAN = 1

// Vlan is one `vlan <id> ... exit` block. Unknown inner lines (for example
// `ip address dhcp-bootp`) are preserved on update so this helper never
// strips L3 settings it does not own.
type Vlan struct {
	ID    int
	Name  string
	Inner []string // trimmed-or-original inner lines, excluding header/exit
}

// GetVlan returns the named VLAN block, if present.
func GetVlan(config []byte, id int) (Vlan, bool) {
	for _, v := range parseVlans(config) {
		if v.ID == id {
			return v, true
		}
	}
	return Vlan{}, false
}

func parseVlans(config []byte) []Vlan {
	lines := splitConfigLines(config)
	var out []Vlan
	for i := 0; i < len(lines); i++ {
		id, ok := vlanHeaderID(strings.TrimSpace(lines[i]))
		if !ok {
			continue
		}
		v := Vlan{ID: id}
		i++
		for i < len(lines) {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "exit" {
				break
			}
			if name, ok := strings.CutPrefix(trimmed, "name "); ok {
				v.Name = unquote(strings.TrimSpace(name))
			}
			v.Inner = append(v.Inner, lines[i])
			i++
		}
		out = append(out, v)
	}
	return out
}

func vlanHeaderID(trimmed string) (int, bool) {
	fields := strings.Fields(trimmed)
	if len(fields) != 2 || fields[0] != "vlan" {
		return 0, false
	}
	id, err := strconv.Atoi(fields[1])
	if err != nil || id < 1 || id > 4094 {
		return 0, false
	}
	return id, true
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// EnsureVlan upserts a VLAN that owns only its id and name. Existing inner
// lines (port membership, IP) are kept; a newly created VLAN gets empty
// port lists and no L3 settings so it cannot steal traffic from VLAN 1.
func EnsureVlan(config []byte, id int, name string) ([]byte, error) {
	if id == managementVLAN {
		return nil, ErrManageVLAN1
	}
	if id < 2 || id > 4094 {
		return nil, errInvalidVLAN
	}

	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	header := "vlan " + strconv.Itoa(id)
	nameLine := "  name " + name

	var out []string
	found := false
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != header {
			out = append(out, lines[i])
			continue
		}
		found = true
		out = append(out, lines[i])
		i++
		wroteName := false
		for i < len(lines) {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "exit" {
				if !wroteName && name != "" {
					out = append(out, nameLine)
				}
				out = append(out, lines[i])
				break
			}
			if strings.HasPrefix(trimmed, "name ") {
				if name != "" && !wroteName {
					out = append(out, nameLine)
					wroteName = true
				}
				i++
				continue
			}
			out = append(out, lines[i])
			i++
		}
	}
	if !found {
		out = append(out,
			header,
			nameLine,
			`  normal ""`,
			`  fixed ""`,
			`  forbidden ""`,
			`  untagged ""`,
			"exit",
		)
	}
	return joinPeeled(out, trailing), nil
}

// RemoveVlan deletes a VLAN block. VLAN 1 cannot be removed.
func RemoveVlan(config []byte, id int) ([]byte, error) {
	if id == managementVLAN {
		return nil, ErrManageVLAN1
	}
	lines, trailing := peelTrailingNewline(splitConfigLines(config))
	header := "vlan " + strconv.Itoa(id)
	var out []string
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != header {
			out = append(out, lines[i])
			continue
		}
		i++
		for i < len(lines) && strings.TrimSpace(lines[i]) != "exit" {
			i++
		}
		// skip the matching exit as well
	}
	return joinPeeled(out, trailing), nil
}

var (
	// ErrManageVLAN1 is returned when a caller tries to create, update, or
	// delete VLAN 1 -- the default/management VLAN on these switches.
	ErrManageVLAN1 = errVLAN("VLAN 1 is the default/management VLAN and cannot be created, changed, or deleted by this provider")
	errInvalidVLAN = errVLAN("vlan_id must be between 2 and 4094")
)

type vlanError string

func errVLAN(s string) error { return vlanError(s) }

func (e vlanError) Error() string { return string(e) }
