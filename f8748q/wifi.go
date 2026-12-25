package f8748q

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	Isolated    bool   `json:"isolated"` // its devices can't reach each other
	MaxClients  int    `json:"max_clients"`
	Security    string `json:"security"`
	Radio       string `json:"radio"`
	RadioOn     bool   `json:"radio_on"`
	Band        string `json:"band"`
	Channel     int    `json:"channel"`
	AutoChannel bool   `json:"auto_channel"`
	Width       string `json:"width"`
	Standard    string `json:"standard"`
	Clients     int    `json:"clients"`
	RxBytes     int64  `json:"rx_bytes"`
	TxBytes     int64  `json:"tx_bytes"`
	// LockedBy is BandSteering or MLO when that feature controls the network, so that
	// UpdateWiFi refuses to change it, and empty otherwise.
	LockedBy string `json:"locked_by,omitempty"`
}

// The features that can lock a network.
const (
	BandSteering = "band steering"
	MLO          = "MLO"
)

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
			Isolated:    ap["VapIsolationEnable"] == "1",
			MaxClients:  int(c.number(ap, "MaxUserNum")),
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
			LockedBy:    lockedBy(config, strings.TrimPrefix(id, instPrefix)),
		})
	}
	if len(list) == 0 {
		return nil, errors.New("router returned no WiFi networks")
	}
	return list, nil
}

// WiFiUpdate holds the settings to change; nil fields are left alone.
type WiFiUpdate struct {
	Enabled    *bool
	SSID       *string
	Password   *string
	Hidden     *bool
	Isolated   *bool
	MaxClients *int
	Security   *string // one of SecurityNames
}

// securities maps the names for WiFiUpdate to the router's. The types without a
// password are left out on purpose, so that no network is opened by mistake.
var securities = []struct{ name, value string }{
	{"wpa2", "WPA2_PSK_AES"},
	{"wpa+wpa2", "WPA_WPA2_PSK_AES"},
	{"wpa2+wpa3", "WPA2_PSK_WPA3_SAE_AES"},
	{"wpa3", "WPA3_SAE_AES"},
}

// SecurityNames returns the security types that WiFiUpdate accepts.
func SecurityNames() []string {
	var names []string
	for _, s := range securities {
		names = append(names, s.name)
	}
	return names
}

// securityValue returns the router's name for a security type, or "".
func securityValue(name string) string {
	for _, s := range securities {
		if s.name == name {
			return s.value
		}
	}
	return ""
}

// Validate checks the update without contacting the router.
func (u WiFiUpdate) Validate() error {
	if u == (WiFiUpdate{}) {
		return errors.New("nothing to change")
	}
	if u.SSID != nil && (len(*u.SSID) < 1 || len(*u.SSID) > 32 || !printableASCII(*u.SSID)) {
		return errors.New("SSID must be 1 to 32 printable ASCII characters")
	}
	if u.Password != nil && (len(*u.Password) < 8 || len(*u.Password) > 63 || !printableASCII(*u.Password)) {
		return errors.New("password must be 8 to 63 printable ASCII characters")
	}
	if u.MaxClients != nil && (*u.MaxClients < 1 || *u.MaxClients > 32) {
		return errors.New("the maximum number of clients must be 1 to 32")
	}
	if u.Security != nil && securityValue(*u.Security) == "" {
		return fmt.Errorf("security must be one of %s", strings.Join(SecurityNames(), ", "))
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
	if u.Hidden != nil {
		names = append(names, "hidden")
	}
	if u.Isolated != nil {
		names = append(names, "isolated")
	}
	if u.MaxClients != nil {
		names = append(names, "max clients")
	}
	if u.Security != nil {
		names = append(names, "security")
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
	if current.lockedBy == BandSteering {
		return fmt.Errorf("%s can't be changed while band steering is on: it takes its name and password from AP1", id)
	}
	if current.lockedBy != "" {
		return fmt.Errorf("%s can't be changed on its own while %s is on", id, current.lockedBy)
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
	err = c.confirm(ctx, id, func() (bool, error) {
		got, err := c.wifiConfig(ctx, id)
		return got.state == want, err
	})
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("WiFi changed", "id", id)
	return nil
}

// wifiState is the part of a slot that UpdateWiFi can change.
type wifiState struct {
	enabled, hidden, isolated bool
	ssid, password            string
	maxClients, security      string // as the router writes them
}

type wifiConfig struct {
	state    wifiState
	ap       map[string]string
	lockedBy string // the feature that controls this slot, if any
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
	if u.Hidden != nil {
		s.hidden = *u.Hidden
	}
	if u.Isolated != nil {
		s.isolated = *u.Isolated
	}
	if u.MaxClients != nil {
		s.maxClients = strconv.Itoa(*u.MaxClients)
	}
	if u.Security != nil {
		s.security = securityValue(*u.Security)
	}
	return s
}

// usesPassword is false for open networks, OWE and WEP.
func (s wifiState) usesPassword() bool {
	return strings.Contains(s.security, "PSK") || strings.Contains(s.security, "SAE")
}

// mloSlots lists the slots that MLO controls, by the value of MLOSSID.
var mloSlots = map[string][]string{
	"1": {"AP5", "AP9"},
	"2": {"AP6", "AP10"},
	"3": {"AP5", "AP9", "AP6", "AP10"},
	"4": {"AP7", "AP11"},
	"5": {"AP5", "AP9", "AP7", "AP11"},
}

// lockedBy returns the feature for which the router's page refuses changes to a
// slot, or "".
func lockedBy(objs objects, id string) string {
	for _, master := range objs["OBJ_MAP_MASTER_ID"] {
		if master["EnBandSteer"] == "1" && (id == "AP5" || id == "AP9") {
			return BandSteering
		}
	}
	for _, mlo := range objs["OBJ_WLANMLO_ID"] {
		if mlo["MloEnable"] == "1" && slices.Contains(mloSlots[mlo["MLOSSID"]], id) {
			return MLO
		}
	}
	return ""
}

func onOff(on bool) string {
	if on {
		return "1"
	}
	return "0"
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
	cfg := wifiConfig{ap: ap, lockedBy: lockedBy(objs, id), state: wifiState{
		enabled: ap["Enable"] == "1", ssid: ap["ESSID"], hidden: ap["ESSIDHideEnable"] == "1",
		isolated: ap["VapIsolationEnable"] == "1", maxClients: ap["MaxUserNum"], security: ap["WebSecType"],
	}}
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
	enable := field{"Enable", onOff(want.enabled)}
	instance := field{"_InstID", current.ap["_InstID"]}

	// A new password is always written, even if it equals the current one.
	if update.Password == nil {
		if want == current.state {
			return nil, nil
		}
		onlySwitched := current.state
		onlySwitched.enabled = want.enabled
		if want == onlySwitched {
			return []field{enable, instance}, nil // what the page's on/off switch sends
		}
	}

	if update.Password != nil && !want.usesPassword() {
		return nil, fmt.Errorf("security is %q, which has no password", want.security)
	}
	if want.usesPassword() && !current.state.usesPassword() && update.Password == nil {
		return nil, errors.New("the network has no password yet, so changing its security needs one")
	}
	if update.Security != nil && current.ap["WLANViewName"] == instPrefix+"RD3" && *update.Security != "wpa3" {
		return nil, errors.New("6 GHz networks only support wpa3")
	}
	// The page sends the other security fields unchanged, even for another type.
	ap := maps.Clone(current.ap)
	ap["WebSecType"] = want.security
	ap["ESSIDHideEnable"] = onOff(want.hidden)
	ap["VapIsolationEnable"] = onOff(want.isolated)
	ap["MaxUserNum"] = want.maxClients
	// Like the page's Apply button: resend the current settings, including the
	// existing password, so that the router doesn't reset any of them.
	form := []field{enable, instance, {"_WEPCONIG", "N"}}
	if want.usesPassword() {
		form = append(form, field{"_PSKCONIG", "Y"}, field{"_InstID_PSK", instance.value + ".PSK1"})
	} else {
		form = append(form, field{"_PSKCONIG", "N"})
	}
	for _, name := range []string{
		"WebSecType", "BeaconType", "WEPAuthMode", "WPAAuthMode", "11iAuthMode", "WPAEncryptType",
		"11iEncryptType", "WPA3AuthMode", "WPA3EncryptType", "ESSIDHideEnable", "WEPKeyIndex",
		"VapIsolationEnable", "MaxUserNum",
	} {
		if value, ok := ap[name]; ok {
			form = append(form, field{name, value})
		}
	}
	form = append(form, field{"ESSID", want.ssid})
	if want.usesPassword() {
		if want.password == "" {
			return nil, errors.New("could not read the current password, which must be sent back")
		}
		key, err := newFormKey()
		if err != nil {
			return nil, err
		}
		value, err := key.encrypt(want.password)
		if err != nil {
			return nil, err
		}
		encode, err := key.field(c.key)
		if err != nil {
			return nil, err
		}
		form = append(form, field{"KeyPassphrase", value}, encode)
	}
	return form, nil
}
