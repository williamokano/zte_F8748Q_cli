package f8748q

import (
	"context"
	"slices"
	"strings"
)

// Radio holds the settings of one band, shared by all its networks.
type Radio struct {
	ID          string `json:"id"`
	Band        string `json:"band"`
	Enabled     bool   `json:"enabled"`
	Channel     int64  `json:"channel"` // in use now, 0 if the radio is off
	AutoChannel bool   `json:"auto_channel"`
	Width       string `json:"width"`     // in use now, empty if the radio is off
	MaxWidth    string `json:"max_width"` // the setting
	Standard    string `json:"standard"`
	Power       string `json:"power"`
	Country     string `json:"country"`
}

// ListRadios returns the radio of every band.
func (c *Client) ListRadios(ctx context.Context) ([]Radio, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, err
	}
	status, err := c.read(ctx, "wlan_wlanstatus_lua.lua")
	if err != nil {
		return nil, err
	}
	if _, err := c.openPage(ctx, wifiPage); err != nil {
		return nil, err
	}
	config, err := c.read(ctx, "wlan_wlanbasicadconf_lua.lua")
	if err != nil {
		return nil, err
	}
	radios := []Radio{}
	for _, r := range config["OBJ_WLANSETTING_ID"] {
		radio := Radio{
			ID:          strings.TrimPrefix(r["_InstID"], instPrefix),
			Band:        r["Band"],
			Enabled:     r["RadioStatus"] == "1",
			AutoChannel: r["AutoChannelEnabled"] == "1",
			MaxWidth:    r["BandWidth"],
			Standard:    r["Standard"],
			Power:       r["TxPower"],
			Country:     r["CountryCode"],
		}
		// Only networks report the channel in use, and only while they are on.
		for _, ap := range status["OBJ_WLANAP_ID"] {
			driver := status.find("OBJ_WLANCONFIGDRV_ID", ap["_InstID"])
			if ap["WLANViewName"] == r["_InstID"] && driver["RealRF"] == "1" {
				radio.Channel = c.number(driver, "ChannelInUsed")
				radio.Width = driver["BandWidthInUsed"]
				break
			}
		}
		radios = append(radios, radio)
	}
	return radios, nil
}

// WPS says whether devices can join a network without its password.
type WPS struct {
	WiFiID  string `json:"wifi_id"`
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"` // button or pin
}

// ListWPS returns the networks that support WPS. It leaves out the PIN.
func (c *Client) ListWPS(ctx context.Context) ([]WPS, error) {
	if _, err := c.openPage(ctx, "wps"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "wlan_wps_lua.lua")
	if err != nil {
		return nil, err
	}
	list := []WPS{}
	for _, w := range data["OBJ_WPS_ID"] {
		id := strings.TrimSuffix(strings.TrimPrefix(w["_InstID"], instPrefix), ".WPS")
		// 6 GHz has no WPS: there, the router repeats the 5 GHz network.
		if slices.ContainsFunc(list, func(seen WPS) bool { return seen.WiFiID == id }) {
			continue
		}
		list = append(list, WPS{
			WiFiID:  id,
			Enabled: w["Enable"] == "1",
			Mode:    meaning(w["WPSMode"], "button", "pin"),
		})
	}
	return list, nil
}

// WiFiAccess says which devices may join a network.
type WiFiAccess struct {
	WiFiID string           `json:"wifi_id"`
	SSID   string           `json:"ssid"`
	Mode   string           `json:"mode"` // off, block (the listed devices) or allow (only those)
	Rules  []WiFiAccessRule `json:"rules"`
}

// WiFiAccessRule is a device in the list.
type WiFiAccessRule struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MAC  string `json:"mac"`
}

// ListWiFiAccess returns the access list of every network. The field names of
// the rules come from the router's page: this was never tried with a rule.
func (c *Client) ListWiFiAccess(ctx context.Context) ([]WiFiAccess, error) {
	if _, err := c.openPage(ctx, wifiPage); err != nil {
		return nil, err
	}
	config, err := c.read(ctx, wifiEndpoint)
	if err != nil {
		return nil, err
	}
	if _, err := c.openPage(ctx, "wlanAdvanced"); err != nil {
		return nil, err
	}
	policies, err := c.read(ctx, "wlan_macfilteraclpolicy_lua.lua")
	if err != nil {
		return nil, err
	}
	rules, err := c.readPage(ctx, "wlanAdvanced", "wlan_macfilterrule_lua.lua")
	if err != nil {
		return nil, err
	}
	modes := map[string]string{"Disabled": "off", "Ban": "block", "Allow": "allow"}
	list := []WiFiAccess{}
	for _, p := range policies["OBJ_WLANAP_ID"] {
		access := WiFiAccess{
			WiFiID: strings.TrimPrefix(p["_InstID"], instPrefix),
			SSID:   config.find("OBJ_WLANAP_ID", p["_InstID"])["ESSID"],
			Mode:   p["ACLPolicy"],
			Rules:  []WiFiAccessRule{},
		}
		if mode, ok := modes[access.Mode]; ok {
			access.Mode = mode
		}
		for _, r := range rules["OBJ_ACLCFG_ID"] {
			if r["Interface"] == p["_InstID"] {
				access.Rules = append(access.Rules, WiFiAccessRule{ID: lastPart(r["_InstID"]), Name: r["Name"], MAC: r["MACAddress"]})
			}
		}
		list = append(list, access)
	}
	return list, nil
}

// Mesh holds the settings for several access points working together, and for
// moving devices between bands and access points.
type Mesh struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	// A device whose signal is weaker than the limit is moved.
	Limit24      int64 `json:"roaming_limit_2_4ghz_dbm"`
	Limit5       int64 `json:"roaming_limit_5ghz_dbm"`
	Limit6       int64 `json:"roaming_limit_6ghz_dbm"`
	Roaming      bool  `json:"roaming_80211kv"`
	FastSteering bool  `json:"steering_80211r"`
	Steering     bool  `json:"device_steering"`
}

// Mesh reads the mesh and roaming settings.
func (c *Client) Mesh(ctx context.Context) (Mesh, error) {
	if _, err := c.openPage(ctx, "smNetSphereMAP"); err != nil {
		return Mesh{}, err
	}
	data, err := c.read(ctx, "Localnet_NetSphere_Mode_lua.lua")
	if err != nil {
		return Mesh{}, err
	}
	mesh, err := one(data, "OBJ_NETSPHERE_MAP_ID")
	if err != nil {
		return Mesh{}, err
	}
	roaming, err := one(data, "OBJ_MULTIAP_ROAM_ID")
	if err != nil {
		return Mesh{}, err
	}
	master, err := one(data, "OBJ_MAP_MASTER_ID")
	if err != nil {
		return Mesh{}, err
	}
	return Mesh{
		Enabled:      mesh["Enable"] == "1",
		Mode:         mesh["Mode"],
		Limit24:      c.number(roaming, "RoamRssiLmt24G"),
		Limit5:       c.number(roaming, "RoamRssiLmt5G"),
		Limit6:       c.number(roaming, "RoamRssiLmt6G"),
		Roaming:      roaming["EnLegacyStaRoam"] == "1",
		FastSteering: master["En11rSteer"] == "1",
		Steering:     master["EnDevSteer"] == "1",
	}, nil
}

// Switch is a feature with nothing to show but on or off.
type Switch struct {
	Enabled bool `json:"enabled"`
}

// MLO reads whether WiFi 7 devices may use several bands at once.
func (c *Client) MLO(ctx context.Context) (Switch, error) {
	// The page for MLO gets it as JSON, this one as XML like everything else.
	mlo, err := c.setting(ctx, wifiPage, "wlan_wlanbasicadconf_lua.lua", "OBJ_WLANMLO_ID")
	return Switch{Enabled: mlo["MloEnable"] == "1"}, err
}
