package f8748q

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	instPrefix   = "DEV.WIFI."
	wifiPage     = "wlanBasic"
	wifiEndpoint = "wlan_wlansssidconf_lua.lua"
)

// WiFi is one of the router's network slots.
type WiFi struct {
	// ID is the router's own slot ID (AP1, AP2, ...). Each slot belongs to one
	// radio and keeps its ID when the network is renamed or turned off.
	ID          string `json:"id"`
	SSID        string `json:"ssid"`
	Enabled     bool   `json:"enabled"`
	Hidden      bool   `json:"hidden"`
	Security    string `json:"security"`
	Radio       string `json:"radio"`
	RadioOn     bool   `json:"radio_on"`
	Band        string `json:"band"`
	Channel     int    `json:"channel"`
	AutoChannel bool   `json:"auto_channel"`
	Width       string `json:"width"`
	Standard    string `json:"standard"`
	Clients     int    `json:"clients"`
	RxBytes     uint64 `json:"rx_bytes"`
	TxBytes     uint64 `json:"tx_bytes"`
}

// ListWiFi returns every slot, in the router's order.
func (c *Client) ListWiFi(ctx context.Context) ([]WiFi, error) {
	if _, err := c.openPage(ctx, "localNetStatus"); err != nil {
		return nil, err
	}
	status, err := c.read(ctx, "wlan_wlanstatus_lua.lua")
	if err != nil {
		return nil, err
	}
	stations, err := c.read(ctx, "wlan_client_stat_lua.lua")
	if err != nil {
		return nil, err
	}
	if _, err := c.openPage(ctx, wifiPage); err != nil {
		return nil, err
	}
	config, err := c.read(ctx, wifiEndpoint)
	if err != nil {
		return nil, err
	}
	radios, err := c.read(ctx, "wlan_wlanbasicadconf_lua.lua")
	if err != nil {
		return nil, err
	}

	clients := map[string]int{}
	for _, station := range stations["OBJ_WLAN_AD_ID"] {
		clients[station["AliasName"]]++
	}
	var list []WiFi
	for _, ap := range config["OBJ_WLANAP_ID"] {
		id, radioID := ap["_InstID"], ap["WLANViewName"]
		radio := radios.find("OBJ_WLANSETTING_ID", radioID)
		driver := status.find("OBJ_WLANCONFIGDRV_ID", id)
		width := driver["BandWidthInUsed"]
		if width == "" {
			width = radio["BandWidth"]
		}
		list = append(list, WiFi{
			ID:          strings.TrimPrefix(id, instPrefix),
			SSID:        ap["ESSID"],
			Enabled:     ap["Enable"] == "1",
			Hidden:      ap["ESSIDHideEnable"] == "1",
			Security:    ap["WebSecType"],
			Radio:       strings.TrimPrefix(radioID, instPrefix),
			RadioOn:     driver["RealRF"] == "1",
			Band:        radio["Band"],
			Channel:     int(c.number(driver, "ChannelInUsed")),
			AutoChannel: radio["AutoChannelEnabled"] == "1",
			Width:       width,
			Standard:    radio["Standard"],
			Clients:     clients[id],
			RxBytes:     c.number(driver, "TotalBytesReceived"),
			TxBytes:     c.number(driver, "TotalBytesSent"),
		})
	}
	if len(list) == 0 {
		return nil, errors.New("router returned no WiFi networks")
	}
	return list, nil
}

// number reads a numeric field. One bad value shouldn't hide the whole list.
func (c *Client) number(fields map[string]string, name string) uint64 {
	text := fields[name]
	if text == "" {
		return 0
	}
	n, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		c.log.Warn("router sent an invalid number, using 0", "instance", fields["_InstID"], "field", name, "value", text)
	}
	return n
}

// WiFiUpdate holds the settings to change; nil fields are left alone.
type WiFiUpdate struct {
	Enabled  *bool
	SSID     *string
	Password *string
}

// Validate checks the update without contacting the router.
func (u WiFiUpdate) Validate() error {
	if u.Enabled == nil && u.SSID == nil && u.Password == nil {
		return errors.New("nothing to change")
	}
	if u.SSID != nil && (len(*u.SSID) < 1 || len(*u.SSID) > 32 || !printableASCII(*u.SSID)) {
		return errors.New("SSID must be 1 to 32 printable ASCII characters")
	}
	if u.Password != nil && (len(*u.Password) < 8 || len(*u.Password) > 63 || !printableASCII(*u.Password)) {
		return errors.New("password must be 8 to 63 printable ASCII characters")
	}
	return nil
}

// names lists the settings the update sets, without their values.
func (u WiFiUpdate) names() []string {
	var names []string
	if u.Enabled != nil {
		names = append(names, "enabled")
	}
	if u.SSID != nil {
		names = append(names, "ssid")
	}
	if u.Password != nil {
		names = append(names, "password")
	}
	return names
}

func printableASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}

var wifiIDPattern = regexp.MustCompile(`^AP[1-9][0-9]*$`)

// ParseWiFiID returns the canonical form of a slot ID, such as AP3 for "ap3".
func ParseWiFiID(id string) (string, error) {
	canonical := strings.ToUpper(id)
	if !wifiIDPattern.MatchString(canonical) {
		return "", fmt.Errorf("invalid WiFi ID %q: expected AP1, AP2, ...", id)
	}
	return canonical, nil
}

// UpdateWiFi changes one slot and confirms the result by reading it back.
func (c *Client) UpdateWiFi(ctx context.Context, id string, update WiFiUpdate) error {
	if err := update.Validate(); err != nil {
		return err
	}
	id, err := ParseWiFiID(id)
	if err != nil {
		return err
	}
	current, err := c.wifiConfig(ctx, id)
	if err != nil {
		return err
	}
	fields, err := c.wifiForm(current, update)
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	if fields == nil {
		c.log.Info("WiFi is already as requested", "id", id)
		return nil
	}
	c.log.Info("changing WiFi", "id", id, "settings", update.names())
	if err := c.apply(ctx, wifiPage, wifiEndpoint, fields); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}

	want := current.with(update)
	const attempts = 5
	for i := 1; ; i++ {
		got, err := c.wifiConfig(ctx, id)
		if err == nil && got.state == want {
			c.log.Info("WiFi changed", "id", id)
			return nil
		}
		c.log.Debug("change not visible yet", "id", id, "attempt", i, "of", attempts, "error", err)
		if i == attempts {
			if err != nil {
				return fmt.Errorf("%s: change sent, but reading it back failed: %w", id, err)
			}
			return fmt.Errorf("%s: router accepted the change but did not apply it", id)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pollInterval):
		}
	}
}

// wifiState is the part of a slot that UpdateWiFi can change.
type wifiState struct {
	enabled        bool
	ssid, password string
}

type wifiConfig struct {
	state wifiState
	ap    map[string]string
}

func (w wifiConfig) with(u WiFiUpdate) wifiState {
	s := w.state
	if u.Enabled != nil {
		s.enabled = *u.Enabled
	}
	if u.SSID != nil {
		s.ssid = *u.SSID
	}
	if u.Password != nil {
		s.password = *u.Password
	}
	return s
}

// usesPassword is false for open networks, OWE and WEP.
func (w wifiConfig) usesPassword() bool {
	security := w.ap["WebSecType"]
	return strings.Contains(security, "PSK") || strings.Contains(security, "SAE")
}

func (c *Client) wifiConfig(ctx context.Context, id string) (wifiConfig, error) {
	token, err := c.openPage(ctx, wifiPage)
	if err != nil {
		return wifiConfig{}, err
	}
	objs, err := c.read(ctx, wifiEndpoint)
	if err != nil {
		return wifiConfig{}, err
	}
	ap := objs.find("OBJ_WLANAP_ID", instPrefix+id)
	if ap == nil {
		return wifiConfig{}, fmt.Errorf("router has no WiFi %s", id)
	}
	cfg := wifiConfig{ap: ap, state: wifiState{enabled: ap["Enable"] == "1", ssid: ap["ESSID"]}}
	if secret := objs.find("OBJ_WLANPSK_ID", instPrefix+id+".PSK1")["KeyPassphrase"]; secret != "" {
		if cfg.state.password, err = decryptSecret(secret, token); err != nil {
			return wifiConfig{}, err
		}
	}
	return cfg, nil
}

// wifiForm builds the form for an update, or nil if nothing would change.
func (c *Client) wifiForm(current wifiConfig, update WiFiUpdate) ([]field, error) {
	want := current.with(update)
	enable := field{"Enable", "0"}
	if want.enabled {
		enable.value = "1"
	}
	instance := field{"_InstID", current.ap["_InstID"]}

	// A new password is always written, even if it equals the current one.
	if update.Password == nil && want.ssid == current.state.ssid {
		if want.enabled == current.state.enabled {
			return nil, nil
		}
		return []field{enable, instance}, nil // what the page's on/off switch sends
	}

	if update.Password != nil && !current.usesPassword() {
		return nil, fmt.Errorf("security is %q, which has no password", current.ap["WebSecType"])
	}
	// Like the page's Apply button: resend the current settings, including the
	// existing password, so that the router doesn't reset any of them.
	form := []field{enable, instance, {"_WEPCONIG", "N"}}
	if current.usesPassword() {
		form = append(form, field{"_PSKCONIG", "Y"}, field{"_InstID_PSK", instance.value + ".PSK1"})
	} else {
		form = append(form, field{"_PSKCONIG", "N"})
	}
	for _, name := range []string{
		"WebSecType", "BeaconType", "WEPAuthMode", "WPAAuthMode", "11iAuthMode", "WPAEncryptType",
		"11iEncryptType", "WPA3AuthMode", "WPA3EncryptType", "ESSIDHideEnable", "WEPKeyIndex",
		"VapIsolationEnable", "MaxUserNum",
	} {
		if value, ok := current.ap[name]; ok {
			form = append(form, field{name, value})
		}
	}
	form = append(form, field{"ESSID", want.ssid})
	if current.usesPassword() {
		if want.password == "" {
			return nil, errors.New("could not read the current password, which must be sent back")
		}
		value, encode, err := encryptSecret(c.key, want.password)
		if err != nil {
			return nil, err
		}
		form = append(form, field{"KeyPassphrase", value}, field{"encode", encode})
	}
	return form, nil
}
