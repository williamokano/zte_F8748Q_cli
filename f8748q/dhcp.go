package f8748q

import "context"

// Lease is an address the router gave to a device. The router keeps it until
// the lease ends, also after the device disconnects.
type Lease struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	PrivateMAC bool   `json:"private_mac"` // see WiFiClient
	Port       string `json:"port"`        // LAN5, or a WiFi ID such as AP3
	// Left is the time until the lease ends: -1 if never, nil if unknown.
	Left *int64 `json:"lease_seconds"`
}

// ListLeases returns the DHCP server's address table.
func (c *Client) ListLeases(ctx context.Context) ([]Lease, error) {
	if _, err := c.openPage(ctx, "lanMgrIpv4"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua")
	if err != nil {
		return nil, err
	}
	leases := []Lease{}
	for _, l := range data["OBJ_DHCPHOSTINFO_ID"] {
		// The router's page hides entries without an address: they have expired.
		if l["IPAddr"] == "" {
			continue
		}
		lease := Lease{
			Name:       l["HostName"],
			IP:         l["IPAddr"],
			MAC:        l["MACAddr"],
			PrivateMAC: privateMAC(l["MACAddr"]),
			Port:       portID(l["PhyPortName"]),
		}
		if l["ExpiredTime"] != "" {
			left := c.number(l, "ExpiredTime")
			lease.Left = &left
		}
		leases = append(leases, lease)
	}
	return leases, nil
}
