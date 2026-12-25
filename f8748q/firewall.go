package f8748q

import "context"

// Firewall holds the general firewall settings.
type Firewall struct {
	Enabled       bool   `json:"enabled"`
	Level         string `json:"level"` // High, Middle or Low
	DoSProtection bool   `json:"dos_protection"`
}

// Firewall reads the general firewall settings.
func (c *Client) Firewall(ctx context.Context) (Firewall, error) {
	level, err := c.setting(ctx, "firewall", "firewall_config_lua.lua", "OBJ_FWLEVEL_ID")
	if err != nil {
		return Firewall{}, err
	}
	dos, err := c.setting(ctx, "firewall", "firewall_dos_lua.lua", "OBJ_FWDOS_ID")
	if err != nil {
		return Firewall{}, err
	}
	return Firewall{Enabled: level["Enable"] == "1", Level: level["Level"], DoSProtection: dos["Enable"] == "1"}, nil
}

// Filters holds the rules that allow or block traffic.
type Filters struct {
	IP  []IPFilter `json:"ip"`
	MAC FilterList `json:"mac"`
	URL FilterList `json:"url"`
}

// FilterList is a list of addresses, which are either blocked or the only ones
// allowed.
type FilterList struct {
	Enabled bool         `json:"enabled"`
	Mode    string       `json:"mode"` // block or allow
	Rules   []FilterRule `json:"rules"`
}

// FilterRule is a MAC address or URL in a FilterList.
type FilterRule struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Match string `json:"match"`
}

// IPFilter is a rule about traffic between addresses. The codes for Action and
// Protocol are the router's own.
type IPFilter struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Action      string `json:"action"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// Filters reads the traffic filters. The field names of the rules come from
// the router's page: this was never tried with a rule.
func (c *Client) Filters(ctx context.Context) (Filters, error) {
	global, err := c.setting(ctx, "filterCriteria", "firewall_filterglobal_lua.lua", "OBJ_FWBASE_ID")
	if err != nil {
		return Filters{}, err
	}
	ip, err := c.readPage(ctx, "filterCriteria", "firewall_ipfilter_lua.lua")
	if err != nil {
		return Filters{}, err
	}
	mac, err := c.readPage(ctx, "filterCriteria", "firewall_macfilterv3_lua.lua")
	if err != nil {
		return Filters{}, err
	}
	url, err := c.readPage(ctx, "filterCriteria", "firewall_urlfilter_m.lua")
	if err != nil {
		return Filters{}, err
	}
	filters := Filters{
		IP:  []IPFilter{},
		MAC: FilterList{Enabled: global["MacFilterEnable"] == "1", Mode: "block", Rules: []FilterRule{}},
		URL: FilterList{Enabled: global["UrlFilterEnable"] == "1", Mode: meaning(global["UrlFilterTarget"], "block", "allow"), Rules: []FilterRule{}},
	}
	if global["MacFilterTarget"] == "Permit" {
		filters.MAC.Mode = "allow"
	}
	for _, r := range ip["OBJ_FWIP_ID"] {
		filters.IP = append(filters.IP, IPFilter{
			ID: lastPart(r["_InstID"]), Name: r["Name"], Enabled: r["Enable"] == "1", Action: r["FilterTarget"],
			Protocol: r["Protocol"], Source: withMask(r["SourceIP"], r["SourceIPMask"]), Destination: withMask(r["DestIP"], r["DestIPMask"]),
		})
	}
	for _, r := range mac["OBJ_MACFILTER_ID"] {
		filters.MAC.Rules = append(filters.MAC.Rules,
			FilterRule{ID: lastPart(r["_InstID"]), Name: r["Name"], Match: r["SrcMacAddr"] + " to " + r["DstMacAddr"]})
	}
	for _, r := range url["OBJ_FWURL_ID"] {
		filters.URL.Rules = append(filters.URL.Rules, FilterRule{ID: lastPart(r["_InstID"]), Name: r["Name"], Match: r["Url"]})
	}
	return filters, nil
}

func withMask(ip, mask string) string {
	if ip == "" || mask == "" {
		return ip
	}
	return ip + "/" + mask
}

// DMZ sends all unexpected traffic from the internet to one device.
type DMZ struct {
	Enabled bool   `json:"enabled"`
	Target  string `json:"target"`
}

// DMZ reads the DMZ settings.
func (c *Client) DMZ(ctx context.Context) (DMZ, error) {
	dmz, err := c.setting(ctx, "dmz", "firewall_dmz_lua.lua", "OBJ_FWDMZ_ID")
	return DMZ{Enabled: dmz["Enable"] == "1", Target: dmz["InternalClient"]}, err
}

// UPnP reads whether devices may open ports by themselves.
func (c *Client) UPnP(ctx context.Context) (Switch, error) {
	upnp, err := c.setting(ctx, "upnp", "upnp_upnp_lua.lua", "OBJ_UPNPCONFIG_ID")
	return Switch{Enabled: upnp["EnableUPnPIGD"] == "1"}, err
}
