package zyxelclient

import "strings"

// SystemInfo is the subset of `show system-information` fields the
// zyxel_system_info data source exposes.
type SystemInfo struct {
	ProductModel    string
	SystemName      string
	FirmwareVersion string
	HardwareVersion string
	SerialNumber    string
	MACAddress      string
}

// GetSystemInfo runs `show system-information` on the device and parses its
// output.
func (c *Client) GetSystemInfo() (SystemInfo, error) {
	raw, err := c.RunShowCommand("show system-information")
	if err != nil {
		return SystemInfo{}, err
	}
	return parseSystemInfo(raw), nil
}

// parseSystemInfo extracts "Key : Value" style lines from raw `show
// system-information` output. Lines that don't match that shape (command
// echo, the prompt, banner text) are ignored rather than treated as
// errors, since the exact framing noise around the real fields isn't part
// of the documented output format.
func parseSystemInfo(raw string) SystemInfo {
	fields := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if key == "" {
			continue
		}
		fields[key] = value
	}

	return SystemInfo{
		ProductModel:    fields["Product Model"],
		SystemName:      fields["System Name"],
		FirmwareVersion: fields["ZyNOS F/W Version"],
		HardwareVersion: fields["Hardware Version"],
		SerialNumber:    fields["Serial Number"],
		MACAddress:      fields["Ethernet Address"],
	}
}
