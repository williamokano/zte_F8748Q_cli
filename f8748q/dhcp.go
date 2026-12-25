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

// Reservation gives a device the same address every time.
type Reservation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MAC  string `json:"mac"`
	IP   string `json:"ip"`
}

// ListReservations returns the fixed addresses.
func (c *Client) ListReservations(ctx context.Context) ([]Reservation, error) {
	if _, err := c.openPage(ctx, "lanMgrIpv4"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "Localnet_LanMgrIpv4_DHCPStaticRule_lua.lua")
	if err != nil {
		return nil, err
	}
	list := []Reservation{}
	for _, r := range data["OBJ_DHCPBIND_ID"] {
		list = append(list, Reservation{ID: lastPart(r["_InstID"]), Name: r["Name"], MAC: r["MACAddr"], IP: r["IPAddr"]})
	}
	return list, nil
}

// DHCP holds the settings of the router's DHCP server.
type DHCP struct {
	Enabled  bool     `json:"enabled"`
	RouterIP string   `json:"router_ip"`
	Netmask  string   `json:"netmask"`
	First    string   `json:"first_ip"`
	Last     string   `json:"last_ip"`
	Lease    int64    `json:"lease_seconds"`
	DNS      []string `json:"dns"`
	Domain   string   `json:"domain"`
}

// DHCP reads the settings of the DHCP server.
func (c *Client) DHCP(ctx context.Context) (DHCP, error) {
	data, err := c.readPage(ctx, "lanMgrIpv4", "Localnet_LanMgrIpv4_DHCPBasicCfg_lua.lua")
	if err != nil {
		return DHCP{}, err
	}
	server, err := one(data, "OBJ_Br0AndDhcpsHosCfg_ID")
	if err != nil {
		return DHCP{}, err
	}
	return DHCP{
		Enabled:  server["ServerEnable"] == "1",
		RouterIP: server["IPAddr"],
		Netmask:  server["SubnetMask"],
		First:    server["MinAddress"],
		Last:     server["MaxAddress"],
		Lease:    c.number(server, "LeaseTime"),
		DNS:      addresses(server["DNSServer1"], server["DNSServer2"]),
		Domain:   server["DomainName"],
	}, nil
}
