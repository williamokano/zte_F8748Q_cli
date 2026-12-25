package f8748q

import (
	"context"
	"strings"
)

// PortForward sends traffic from the internet to a device in the network. Each
// range has the same first and last port if it is a single port.
type PortForward struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	Protocol      string `json:"protocol"` // tcp, udp or tcp+udp
	ExternalFirst int64  `json:"external_port_first"`
	ExternalLast  int64  `json:"external_port_last"`
	Target        string `json:"target"`
	InternalFirst int64  `json:"internal_port_first"`
	InternalLast  int64  `json:"internal_port_last"`
	// Traffic is accepted from this range only. Both are empty for anywhere.
	SourceFirst string `json:"source_first"`
	SourceLast  string `json:"source_last"`
}

// ListPortForwards returns every rule, enabled or not.
func (c *Client) ListPortForwards(ctx context.Context) ([]PortForward, error) {
	if _, err := c.openPage(ctx, "portForwarding"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "firewall_portforwarding_lua.lua")
	if err != nil {
		return nil, err
	}
	rules := []PortForward{}
	for _, r := range data["OBJ_FWPM_ID"] {
		protocol := strings.ToLower(r["Protocol"])
		if protocol == "both" {
			protocol = "tcp+udp"
		}
		rules = append(rules, PortForward{
			ID:            lastPart(r["_InstID"]),
			Name:          r["Alias"],
			Enabled:       r["Enable"] == "1",
			Protocol:      protocol,
			ExternalFirst: c.number(r, "ExternalPort"),
			ExternalLast:  c.number(r, "ExternalPortEndRange"),
			Target:        r["InternalClient"],
			InternalFirst: c.number(r, "InternalPort"),
			InternalLast:  c.number(r, "InternalPortEndRange"),
			SourceFirst:   address(r["RemoteHost"]),
			SourceLast:    address(r["RemoteHostEndRange"]),
		})
	}
	return rules, nil
}
