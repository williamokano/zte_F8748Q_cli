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
	radioEndpoint       = "wlan_wlanbasicadconf_lua.lua"
	radioSwitchEndpoint = "wlan_wlanbasiconoff_lua.lua"
	radioObject         = "OBJ_WLANSETTING_ID"
)

// RadioUpdate holds the settings to change; nil fields are left alone.
type RadioUpdate struct {
	Channel *int // 0 lets the router choose
	Width   *int // in MHz, 0 lets the router choose
	Power   *int // in percent
}

// Validate checks the update without contacting the router. Which channels and
// widths are possible also depends on the band, so UpdateRadio checks more.
func (u RadioUpdate) Validate() error {
	if u == (RadioUpdate{}) {
		return errors.New("nothing to change")
	}
	if u.Channel != nil && *u.Channel < 0 {
		return errors.New("channel must be a number or auto")
	}
	if u.Width != nil && !slices.Contains([]int{0, 20, 40, 80, 160, 320}, *u.Width) {
		return errors.New("width must be 20, 40, 80, 160, 320 or auto")
	}
	if u.Power != nil && !slices.Contains([]int{20, 40, 60, 80, 100}, *u.Power) {
		return errors.New("power must be 20, 40, 60, 80 or 100")
	}
	return nil
}

var radioIDPattern = regexp.MustCompile(`^RD[1-9][0-9]*$`)

// ParseRadioID returns the canonical form of a radio ID, such as RD1 for "rd1".
func ParseRadioID(id string) (string, error) {
	canonical := strings.ToUpper(id)
	if !radioIDPattern.MatchString(canonical) {
		return "", errors.New("invalid radio ID: expected RD1, RD2, ...")
	}
	return canonical, nil
}

// UpdateRadio changes the settings of one band, which all its networks share, and
// confirms the result by reading it back.
func (c *Client) UpdateRadio(ctx context.Context, id string, update RadioUpdate) error {
	id, err := ParseRadioID(id)
	if err != nil {
		return err
	}
	if err := update.Validate(); err != nil {
		return err
	}
	data, err := c.readPage(ctx, wifiPage, radioEndpoint)
	if err != nil {
		return err
	}
	current := data.find(radioObject, instPrefix+id)
	if current == nil {
		return fmt.Errorf("router has no radio %s", id)
	}
	if len(data["OBJ_WIFI_BLOCK_ID"]) > 0 {
		return errors.New("the router returned settings that this tool doesn't know, which a change could reset")
	}
	want, err := update.apply(current, data["OBJ_CHANNEL_ID"])
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	if sameRadio(want, current) {
		c.log.Info("radio is already as requested", "id", id)
		return nil
	}
	form, err := radioForm(want)
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("changing radio", "id", id, "band", want["Band"])
	if err := c.apply(ctx, wifiPage, radioEndpoint, form); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	return c.confirmRadios(ctx, id, replaceRadio(data[radioObject], want))
}

// SwitchRadio turns a band on or off, with all its networks.
func (c *Client) SwitchRadio(ctx context.Context, id string, enabled bool) error {
	id, err := ParseRadioID(id)
	if err != nil {
		return err
	}
	data, err := c.readPage(ctx, wifiPage, radioEndpoint)
	if err != nil {
		return err
	}
	current := data.find(radioObject, instPrefix+id)
	if current == nil {
		return fmt.Errorf("router has no radio %s", id)
	}
	if current["RadioStatus"] == onOff(enabled) {
		c.log.Info("radio is already as requested", "id", id)
		return nil
	}
	changed := maps.Clone(current)
	changed["RadioStatus"] = onOff(enabled)
	want := replaceRadio(data[radioObject], changed)

	// One form switches all radios. The fields without a number come from the
	// page's hidden template.
	form := []field{{"RadioStatus", ""}}
	for i, r := range want {
		for _, name := range []string{"_InstID", "Band", "RadioStatus"} {
			if r[name] == "" {
				return fmt.Errorf("router did not return %s of radio %d, which must be sent back", name, i+1)
			}
			form = append(form, field{fmt.Sprintf("%s_%d", name, i), r[name]})
		}
	}
	form = append(form, field{"_InstID", ""}, field{"Band", ""})
	c.log.Info("switching radio", "id", id, "band", current["Band"], "enabled", enabled)
	if err := c.apply(ctx, wifiPage, radioSwitchEndpoint, form); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	return c.confirmRadios(ctx, id, want)
}

func replaceRadio(radios []map[string]string, changed map[string]string) []map[string]string {
	radios = slices.Clone(radios)
	for i, r := range radios {
		if r["_InstID"] == changed["_InstID"] {
			radios[i] = changed
		}
	}
	return radios
}

// confirmRadios waits until all radios are as wanted, also those that were not
// meant to change.
func (c *Client) confirmRadios(ctx context.Context, id string, want []map[string]string) error {
	err := c.confirm(ctx, id, func() (bool, error) {
		got, err := c.readPage(ctx, wifiPage, radioEndpoint)
		return slices.EqualFunc(got[radioObject], want, sameRadio), err
	})
	if errors.Is(err, errNotApplied) {
		err = errors.New("the radios are not as expected after the change: list them to see what happened")
	}
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("radio changed", "id", id)
	return nil
}

// sameRadio ignores what the router chooses by itself: the channel while it is
// automatic, and SideBand when the page doesn't send it.
func sameRadio(a, b map[string]string) bool {
	a, b = maps.Clone(a), maps.Clone(b)
	if !usesSideBand(a) && !usesSideBand(b) {
		delete(a, "SideBand")
		delete(b, "SideBand")
	}
	if a["AutoChannelEnabled"] == "1" && b["AutoChannelEnabled"] == "1" {
		delete(a, "Channel")
		delete(b, "Channel")
	}
	return maps.Equal(a, b)
}

// apply returns the settings of the radio after the update. It refuses what the
// router's page doesn't offer.
func (u RadioUpdate) apply(current map[string]string, channels []map[string]string) (map[string]string, error) {
	r := maps.Clone(current)
	if u.Power != nil {
		r["TxPower"] = strconv.Itoa(*u.Power) + "%"
	}
	if u.Width != nil {
		r["BandWidth"] = "Auto"
		if *u.Width > 0 {
			r["BandWidth"] = strconv.Itoa(*u.Width) + "MHz"
		}
		if widths := radioWidths(r["Band"], r["Standard"]); !slices.Contains(widths, r["BandWidth"]) {
			return nil, fmt.Errorf("a width of %s is not possible at %s with standard %s: use one of %s",
				r["BandWidth"], r["Band"], r["Standard"], strings.Join(widths, ", "))
		}
	}
	if u.Channel != nil {
		r["AutoChannelEnabled"] = onOff(*u.Channel == 0)
		if *u.Channel > 0 {
			r["Channel"] = strconv.Itoa(*u.Channel)
		}
	}
	if u.Channel == nil && u.Width == nil || r["AutoChannelEnabled"] == "1" {
		return r, nil
	}
	allowed := allowedChannels(r, channels)
	if !slices.Contains(allowed, r["Channel"]) {
		return nil, fmt.Errorf("channel %s is not allowed in this country at %s with a width of %s: use one of %s, or auto",
			r["Channel"], r["Band"], r["BandWidth"], strings.Join(allowed, ", "))
	}
	if sides := sideBands(r, allowed); len(sides) > 0 && !slices.Contains(sides, r["SideBand"]) {
		r["SideBand"] = sides[0]
	}
	return r, nil
}

// radioWidths lists what the page offers.
func radioWidths(band, standard string) []string {
	standards := strings.Split(standard, ",")
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return slices.Contains(standards, name) })
	}
	if !has("n", "ac", "ax") {
		return []string{"20MHz"}
	}
	widths := []string{"Auto", "20MHz", "40MHz"}
	if band != "2.4GHz" && has("ac", "ax") {
		widths = append(widths, "80MHz", "160MHz")
	}
	if band == "6GHz" && has("be") {
		widths = append(widths, "320MHz")
	}
	return widths
}

// allowedChannels looks up the router's own list for the country.
func allowedChannels(r map[string]string, channels []map[string]string) []string {
	for _, list := range channels {
		if list["CountryCode"] == r["CountryCode"] && list["Band"] == r["Band"] && list["BandWidth"] == r["BandWidth"] {
			return strings.Split(list["ChannelList"], ",")
		}
	}
	return nil
}

// usesSideBand reports whether the page sends SideBand.
func usesSideBand(r map[string]string) bool {
	return r["Band"] == "2.4GHz" && r["AutoChannelEnabled"] != "1" && (r["BandWidth"] == "40MHz" || r["BandWidth"] == "Auto")
}

// sideBands says on which side of a fixed 2.4 GHz channel the second half of a
// wide one can be. It is empty if that doesn't apply.
func sideBands(r map[string]string, allowed []string) []string {
	if !usesSideBand(r) {
		return nil
	}
	channel, _ := strconv.Atoi(r["Channel"])
	var sides []string
	if channel >= 5 {
		sides = append(sides, "BelowControlChannel")
	}
	if last, _ := strconv.Atoi(allowed[len(allowed)-1]); channel <= last-4 {
		sides = append(sides, "AboveControlChannel")
	}
	return sides
}

// absentRadioFields are not returned by this router, so its page sends them empty.
var absentRadioFields = []string{"_InstID_WIFIBLOCK", "Wifi1Block", "Wifi2Block", "Wifi3Block", "MUMIMOEnable"}

// radioForm lists what the page's button sends, in the same order.
func radioForm(r map[string]string) ([]field, error) {
	var form []field
	for _, name := range []string{
		"_InstID", "_InstID_WIFIBLOCK", "Wifi1Block", "Wifi2Block", "Wifi3Block", "BasicDataRates", "OpDataRates",
		"11nMode", "GreenField", "MUMIMOEnable", "AutoChannelEnabled", "Band", "Channel", "SideBand", "Standard",
		"BandWidth", "UPLinkOFDMA", "CountryCode", "SGIEnabled", "BeaconInterval", "TxPower", "PowerEnhance", "PreambleType",
	} {
		if name == "SideBand" && !usesSideBand(r) {
			continue
		}
		value, ok := r[name]
		if !ok && !slices.Contains(absentRadioFields, name) {
			return nil, fmt.Errorf("router did not return %s, which must be sent back", name)
		}
		if name == "Channel" && r["AutoChannelEnabled"] == "1" {
			value = "NULL"
		}
		form = append(form, field{name, value})
	}
	return form, nil
}
