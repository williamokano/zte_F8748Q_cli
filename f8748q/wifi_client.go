package f8748q

import (
	"context"
	"net"
	"strconv"
	"strings"
)

// WiFiClient is a device that is, or recently was, connected over WiFi. When
// Online is false, everything about the connection is empty. Name and SSID are free text
// chosen by others, so don't print them on a terminal without cleaning them.
type WiFiClient struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
	IPv6 string `json:"ipv6"`
	MAC  string `json:"mac"`
	// PrivateMAC means the address was set by software, not assigned by the
	// manufacturer. Phones do this for privacy, but so do virtual machines.
	PrivateMAC bool   `json:"private_mac"`
	Online     bool   `json:"online"`
	WiFiID     string `json:"wifi_id"`
	SSID       string `json:"ssid"`
	Band       string `json:"band"`
	Width      string `json:"width"`
	Mode       string `json:"mode"` // such as 11ax
	MCS        int64  `json:"mcs"`
	Signal     int64  `json:"signal_dbm"`
	Noise      int64  `json:"noise_dbm"`
	SNR        int64  `json:"snr_db"`
	RxRate     int64  `json:"rx_rate_kbps"`
	TxRate     int64  `json:"tx_rate_kbps"`
	// The highest counters seen were just below 2^32, so they probably start
	// again from zero there.
	RxBytes   int64 `json:"rx_bytes"`
	TxBytes   int64 `json:"tx_bytes"`
	RxPackets int64 `json:"rx_packets"`
	TxPackets int64 `json:"tx_packets"`
	Connected int64 `json:"connected_seconds"`
	// Lease is the time left until the router forgets the device's address: -1
	// if never. It is nil if unknown, as it always is in ListWiFiClients.
	Lease *int64 `json:"lease_seconds"`
}

// ListWiFiClients returns the connected devices, in the router's order.
func (c *Client) ListWiFiClients(ctx context.Context) ([]WiFiClient, error) {
	clients, _, err := c.wifiClients(ctx)
	return clients, err
}

// ListAllWiFiClients returns the connected devices, followed by those that are
// gone but still have an address reserved in the router's DHCP table.
func (c *Client) ListAllWiFiClients(ctx context.Context) ([]WiFiClient, error) {
	clients, status, err := c.wifiClients(ctx)
	if err != nil {
		return nil, err
	}
	leases, err := c.readLeases(ctx)
	if err != nil {
		return nil, err
	}
	online := map[string]int{}
	for i, client := range clients {
		online[strings.ToLower(client.MAC)] = i
	}
	for _, lease := range leases {
		var left *int64
		if lease["ExpiredTime"] != "" {
			n := c.number(lease, "ExpiredTime")
			left = &n
		}
		if i, ok := online[strings.ToLower(lease["MACAddr"])]; ok {
			clients[i].Lease = left
			if clients[i].Name == "" {
				clients[i].Name = lease["HostName"]
			}
			continue
		}
		// SSID5 is the network AP5. Other ports, such as LAN5, are cables.
		slot, ok := strings.CutPrefix(lease["PhyPortName"], "SSID")
		if !ok {
			continue
		}
		ap := status.find("OBJ_WLANAP_ID", instPrefix+"AP"+slot)
		clients = append(clients, WiFiClient{
			Name:       lease["HostName"],
			IP:         lease["IPAddr"],
			MAC:        lease["MACAddr"],
			PrivateMAC: privateMAC(lease["MACAddr"]),
			WiFiID:     "AP" + slot,
			SSID:       ap["ESSID"],
			Band:       status.find("OBJ_WLANSETTING_ID", ap["WLANViewName"])["Band"],
			Lease:      left,
		})
	}
	return clients, nil
}

// wifiClients also returns the status of the networks, to look up their names.
func (c *Client) wifiClients(ctx context.Context) ([]WiFiClient, objects, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, nil, err
	}
	status, err := c.read(ctx, "wlan_wlanstatus_lua.lua")
	if err != nil {
		return nil, nil, err
	}
	stations, err := c.read(ctx, "wlan_client_stat_lua.lua")
	if err != nil {
		return nil, nil, err
	}
	clients := []WiFiClient{} // an empty list, not null, in JSON
	for _, s := range stations["OBJ_WLAN_AD_ID"] {
		// AliasName is the network's ID, and BAND is the channel width.
		ap := status.find("OBJ_WLANAP_ID", s["AliasName"])
		radio := status.find("OBJ_WLANSETTING_ID", ap["WLANViewName"])
		clients = append(clients, WiFiClient{
			Name:       s["HostName"],
			IP:         s["IPAddress"],
			IPv6:       s["IPV6Address"],
			MAC:        s["MACAddress"],
			PrivateMAC: privateMAC(s["MACAddress"]),
			Online:     true,
			WiFiID:     strings.TrimPrefix(s["AliasName"], instPrefix),
			SSID:       s["SSIDName"],
			Band:       radio["Band"],
			Width:      s["BAND"],
			Mode:       s["CurrentMode"],
			MCS:        c.number(s, "MCS"),
			Signal:     c.number(s, "RSSI"),
			Noise:      c.number(s, "NOISE"),
			SNR:        c.number(s, "SNR"),
			RxRate:     c.number(s, "RxRate"),
			TxRate:     c.number(s, "TxRate"),
			RxBytes:    c.number(s, "RXBytes"),
			TxBytes:    c.number(s, "TXBytes"),
			RxPackets:  c.number(s, "RXPackets"),
			TxPackets:  c.number(s, "TXPackets"),
			Connected:  c.number(s, "LinkTime"),
		})
	}
	return clients, status, nil
}

// privateMAC checks the bit that marks an address as not assigned by a
// manufacturer.
func privateMAC(mac string) bool {
	address, err := net.ParseMAC(mac)
	return err == nil && address[0]&2 != 0
}

// number reads a numeric field. One bad value shouldn't hide the whole list.
func (c *Client) number(fields map[string]string, name string) int64 {
	text := fields[name]
	if text == "" {
		return 0
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		c.log.Warn("router sent an invalid number, using 0", "instance", fields["_InstID"], "field", name, "value", text)
		return 0
	}
	return n
}
