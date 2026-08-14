package zyxelclient

import (
	"fmt"
	"strings"
)

const minConfigBytes = 80

// validateConfigWrite refuses uploads that would likely isolate the switch
// from management or from the LAN. It is the last line of defense for a
// device that may sit in the path to the ISP router.
func validateConfigWrite(current, next []byte) error {
	if len(strings.TrimSpace(string(next))) < minConfigBytes {
		return fmt.Errorf("refusing to upload config: payload is too small (%d bytes) and would likely wipe the switch", len(next))
	}
	if !hasExactLine(next, "vlan 1") {
		return fmt.Errorf("refusing to upload config: VLAN 1 (default/management) would be removed")
	}
	if hasExactLine(current, "interface vlan 1") && !hasExactLine(next, "interface vlan 1") {
		return fmt.Errorf("refusing to upload config: would remove interface vlan 1 (the switch's own management L3 interface)")
	}
	if hasExactLine(next, "no service-control ssh") && !hasExactLine(current, "no service-control ssh") {
		return fmt.Errorf("refusing to upload config: would disable SSH, which would lock this provider out of the device")
	}
	return nil
}

func hasExactLine(config []byte, want string) bool {
	for _, line := range splitConfigLines(config) {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}
