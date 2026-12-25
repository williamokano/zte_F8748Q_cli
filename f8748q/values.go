package f8748q

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// number reads a numeric field. One bad value shouldn't hide everything else.
func (c *Client) number(fields map[string]string, name string) int64 {
	text := fields[name]
	if text == "" {
		return 0
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		c.warnNumber(fields, name)
		return 0
	}
	return n
}

// decimal is like number, for values with a fraction or a unit such as 77℃.
func (c *Client) decimal(fields map[string]string, name string) float64 {
	text := strings.TrimSpace(strings.TrimRight(fields[name], "℃%"))
	if text == "" {
		return 0
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil {
		c.warnNumber(fields, name)
		return 0
	}
	return n
}

func (c *Client) warnNumber(fields map[string]string, name string) {
	c.log.Warn("router sent an invalid number, using 0", "instance", fields["_InstID"], "field", name, "value", fields[name])
}

// meaning translates a code: "0" is the first name, "1" the second. An unknown
// code is returned as it is.
func meaning(code string, names ...string) string {
	if n, err := strconv.Atoi(code); err == nil && n >= 0 && n < len(names) {
		return names[n]
	}
	return code
}

// portID turns SSID5 into AP5, the ID used everywhere else for that network.
// Other ports, such as LAN5, stay as they are.
func portID(name string) string {
	if slot, ok := strings.CutPrefix(name, "SSID"); ok {
		return "AP" + slot
	}
	return name
}

// address drops the zero addresses that the router uses for "none".
func address(text string) string {
	if ip := net.ParseIP(text); ip != nil && ip.IsUnspecified() {
		return ""
	}
	return text
}

func addresses(list ...string) []string {
	found := []string{}
	for _, text := range list {
		if text = address(text); text != "" {
			found = append(found, text)
		}
	}
	return found
}

// privateMAC checks the bit that marks an address as not assigned by a
// manufacturer.
func privateMAC(mac string) bool {
	address, err := net.ParseMAC(mac)
	return err == nil && address[0]&2 != 0
}

// lastPart shortens an instance ID, such as DEV.NAT.PtMapping1 to PtMapping1.
func lastPart(id string) string { return id[strings.LastIndex(id, ".")+1:] }

// one returns the only instance of an object. A missing one is an error,
// because every setting would otherwise look turned off.
func one(data objects, name string) (map[string]string, error) {
	if len(data[name]) == 0 {
		return nil, fmt.Errorf("router did not return %s", name)
	}
	return data[name][0], nil
}

// setting reads the only instance of an object from a page.
func (c *Client) setting(ctx context.Context, page, tag, name string) (map[string]string, error) {
	data, err := c.readPage(ctx, page, tag)
	if err != nil {
		return nil, err
	}
	return one(data, name)
}
