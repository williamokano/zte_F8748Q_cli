package f8748q

import "context"

// WAN is a connection to the internet provider.
type WAN struct {
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Type      string   `json:"type"`        // such as PPPoE
	Status    string   `json:"status"`      // IPv4, such as Connected
	StatusV6  string   `json:"status_ipv6"` // Unconfigured if IPv6 is off
	LastError string   `json:"last_error"`  // empty if none
	IP        string   `json:"ip"`
	Gateway   string   `json:"gateway"`
	DNS       []string `json:"dns"`
	VLAN      int64    `json:"vlan"` // 0 if none
	MTU       int64    `json:"mtu"`
	Uptime    int64    `json:"uptime_seconds"`
	RxBytes   int64    `json:"rx_bytes"`
	TxBytes   int64    `json:"tx_bytes"`
	RxPackets int64    `json:"rx_packets"`
	TxPackets int64    `json:"tx_packets"`
	RxErrors  int64    `json:"rx_errors"`
	TxErrors  int64    `json:"tx_errors"`
}

// ListWAN returns the internet connections. It leaves out the login name.
func (c *Client) ListWAN(ctx context.Context) ([]WAN, error) {
	if _, err := c.openPage(ctx, "ethWanStatus"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "wan_internetstatus_lua.lua", field{"TypeUplink", "2"}, field{"pageType", "1"})
	if err != nil {
		return nil, err
	}
	list := []WAN{}
	for _, w := range data["ID_WAN_COMFIG"] { // the router's spelling
		wan := WAN{
			Name:      w["WANCName"],
			Enabled:   w["Enable"] == "1",
			Type:      w["TransType"],
			Status:    w["ConnStatus"],
			StatusV6:  w["ConnStatus6"],
			IP:        address(w["IPAddress"]),
			Gateway:   address(w["GateWay"]),
			DNS:       addresses(w["DNS1"], w["DNS2"], w["DNS3"]),
			MTU:       c.number(w, "MTU"),
			Uptime:    c.number(w, "UpTime"),
			RxBytes:   c.number(w, "RxBytes"),
			TxBytes:   c.number(w, "TxBytes"),
			RxPackets: c.number(w, "RxPackets"),
			TxPackets: c.number(w, "TxPackets"),
			RxErrors:  c.number(w, "ErrorsReceived"),
			TxErrors:  c.number(w, "ErrorsSent"),
		}
		if w["ConnError"] != "ERROR_NONE" {
			wan.LastError = w["ConnError"]
		}
		if w["VlanEnable"] == "1" {
			wan.VLAN = c.number(w, "VLANID")
		}
		list = append(list, wan)
	}
	return list, nil
}

// Fibre is the state of the optical connection.
type Fibre struct {
	Registration string  `json:"registration"` // "operation" when it works
	SignalLost   bool    `json:"signal_lost"`
	RxPower      float64 `json:"rx_dbm"`
	TxPower      float64 `json:"tx_dbm"`
	Temperature  float64 `json:"module_celsius"`
	Voltage      float64 `json:"module_millivolts"`
	Current      float64 `json:"laser_milliamps"`
	Uptime       int64   `json:"uptime_seconds"`
}

// Fibre reads the state of the optical module.
func (c *Client) Fibre(ctx context.Context) (Fibre, error) {
	if _, err := c.openPage(ctx, "ponopticalinfo"); err != nil {
		return Fibre{}, err
	}
	data, err := c.read(ctx, "optical_info_lua.lua")
	if err != nil {
		return Fibre{}, err
	}
	module := data.find("OBJ_PON_OPTICALPARA_ID", "IGD")
	return Fibre{
		Registration: meaning(data.find("OBJ_GPONREGSTATUS_ID", "IGD")["RegStatus"],
			"unknown", "initial", "standby", "serial number", "ranging", "operation", "popup", "emergency stop"),
		SignalLost:  data.find("OBJ_LOS_INFO_ID", "IGD")["LosInfo"] == "1",
		RxPower:     c.decimal(module, "RxPower"),
		TxPower:     c.decimal(module, "TxPower"),
		Temperature: c.decimal(module, "Temp"),
		Voltage:     c.decimal(module, "Volt"),
		Current:     c.decimal(module, "Current"),
		Uptime:      c.number(data.find("OBJ_PON_POWERONTIME_ID", "IGD"), "PONOnTime"),
	}, nil
}
