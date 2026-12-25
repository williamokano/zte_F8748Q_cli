package f8748q

import (
	"context"
	"strings"
)

// LANClient is a device that is, or recently was, connected by cable. Name is
// free text chosen by the device.
type LANClient struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	IPv6       string `json:"ipv6"`
	MAC        string `json:"mac"`
	PrivateMAC bool   `json:"private_mac"` // see WiFiClient
	Port       string `json:"port"`
	Online     bool   `json:"online"`
	// Lease is the time left until the router forgets the device's address: -1
	// if never. It is nil if unknown, as it always is in ListLANClients.
	Lease *int64 `json:"lease_seconds"`
}

// ListLANClients returns the connected devices, in the router's order.
func (c *Client) ListLANClients(ctx context.Context) ([]LANClient, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "accessdev_landevs_lua.lua")
	if err != nil {
		return nil, err
	}
	clients := []LANClient{}
	for _, d := range data["OBJ_ACCESSDEV_ID"] {
		clients = append(clients, LANClient{
			Name:       d["HostName"],
			IP:         d["IPAddress"],
			IPv6:       d["IPV6Address"],
			MAC:        d["MACAddress"],
			PrivateMAC: privateMAC(d["MACAddress"]),
			Port:       d["AliasName"],
			Online:     true,
		})
	}
	return clients, nil
}

// ListAllLANClients returns the connected devices, followed by those that are
// gone but still have an address reserved in the router's DHCP table.
func (c *Client) ListAllLANClients(ctx context.Context) ([]LANClient, error) {
	clients, err := c.ListLANClients(ctx)
	if err != nil {
		return nil, err
	}
	leases, err := c.ListLeases(ctx)
	if err != nil {
		return nil, err
	}
	online := map[string]int{}
	for i, client := range clients {
		online[strings.ToLower(client.MAC)] = i
	}
	for _, lease := range leases {
		if i, ok := online[strings.ToLower(lease.MAC)]; ok {
			clients[i].Lease = lease.Left
			if clients[i].Name == "" {
				clients[i].Name = lease.Name
			}
		} else if strings.HasPrefix(lease.Port, "LAN") {
			clients = append(clients, LANClient{
				Name:       lease.Name,
				IP:         lease.IP,
				MAC:        lease.MAC,
				PrivateMAC: lease.PrivateMAC,
				Port:       lease.Port,
				Lease:      lease.Left,
			})
		}
	}
	return clients, nil
}

// LANPort is one of the router's network sockets.
type LANPort struct {
	ID         string `json:"id"`
	Status     string `json:"status"` // up, no link, error or disabled
	Speed      int64  `json:"speed_mbps"`
	Duplex     string `json:"duplex"`
	RxBytes    int64  `json:"rx_bytes"`
	TxBytes    int64  `json:"tx_bytes"`
	RxPackets  int64  `json:"rx_packets"`
	TxPackets  int64  `json:"tx_packets"`
	RxErrors   int64  `json:"rx_errors"`
	TxErrors   int64  `json:"tx_errors"`
	RxDiscards int64  `json:"rx_discards"`
	TxDiscards int64  `json:"tx_discards"`
}

// ListLANPorts returns every port, connected or not.
func (c *Client) ListLANPorts(ctx context.Context) ([]LANPort, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "status_lan_info_lua.lua")
	if err != nil {
		return nil, err
	}
	ports := []LANPort{}
	for _, p := range data["OBJ_PON_PORT_BASIC_STATUS_ID"] {
		port := LANPort{
			ID:         "LAN" + strings.TrimPrefix(p["_InstID"], "DEV.ETH.IF"),
			Status:     meaning(p["Status"], "up", "no link", "error", "disabled"),
			RxBytes:    c.number(p, "InBytes"),
			TxBytes:    c.number(p, "OutBytes"),
			RxPackets:  c.number(p, "InPkts"),
			TxPackets:  c.number(p, "OutPkts"),
			RxErrors:   c.number(p, "InError"),
			TxErrors:   c.number(p, "OutError"),
			RxDiscards: c.number(p, "InDiscard"),
			TxDiscards: c.number(p, "OutDiscard"),
		}
		// Without a link, the router reports a made-up 10 Mbps half duplex.
		if port.Status == "up" {
			port.Duplex = p["Duplex"]
			if p["Speed"] != "Auto" {
				port.Speed = c.number(p, "Speed")
			}
		}
		ports = append(ports, port)
	}
	return ports, nil
}

// MACEntry is an address the router has recently seen traffic from.
type MACEntry struct {
	MAC        string `json:"mac"`
	PrivateMAC bool   `json:"private_mac"` // see WiFiClient
	Port       string `json:"port"`        // LAN5, a WiFi ID such as AP3, or the router's own bridge
	// Expires is the time until the entry is removed, unless the router sees
	// more traffic from it.
	Expires float64 `json:"expires_seconds"`
}

// ListMACs returns the router's MAC address table.
func (c *Client) ListMACs(ctx context.Context) ([]MACEntry, error) {
	if _, err := c.openPage(ctx, "macTable"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "macinfo_mactable_lua.lua")
	if err != nil {
		return nil, err
	}
	entries := []MACEntry{}
	for _, e := range data["OBJ_GETMACINST_ID"] {
		entries = append(entries, MACEntry{
			MAC:        e["MACAddr"],
			PrivateMAC: privateMAC(e["MACAddr"]),
			Port:       portID(e["LanName"]),
			Expires:    c.decimal(e, "AgingTm"),
		})
	}
	return entries, nil
}
