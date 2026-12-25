package f8748q

import (
	"context"
	"fmt"
	"slices"
)

const (
	wpsPage     = "wps"
	wpsEndpoint = "wlan_wps_lua.lua"
)

// wpsModes are the meanings of WPSMode, starting at 0.
var wpsModes = []string{"button", "pin"}

// UpdateWPS turns WPS on or off for one network and confirms the result by reading
// it back. Turning it on selects the button, the only mode that the router's page
// offers. It doesn't start pairing.
func (c *Client) UpdateWPS(ctx context.Context, id string, enabled bool) error {
	id, err := ParseWiFiID(id)
	if err != nil {
		return err
	}
	list, err := c.ListWPS(ctx)
	if err != nil {
		return err
	}
	find := func(list []WPS) int {
		return slices.IndexFunc(list, func(w WPS) bool { return w.WiFiID == id })
	}
	i := find(list)
	if i < 0 {
		return fmt.Errorf("%s has no WPS", id)
	}
	current := list[i]
	if current.Enabled == enabled {
		c.log.Info("WPS is already as requested", "id", id)
		return nil
	}
	want := WPS{WiFiID: id, Enabled: enabled, Mode: current.Mode}
	if enabled {
		if want.Mode = "button"; current.Mode != want.Mode {
			c.log.Warn("WPS will use the button instead of the current mode", "id", id, "mode", current.Mode)
		}
	}
	c.log.Info("changing WPS", "id", id, "enabled", enabled)
	if err := c.apply(ctx, wpsPage, wpsEndpoint, wpsForm(want)); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	err = c.confirm(ctx, id, func() (bool, error) {
		got, err := c.ListWPS(ctx)
		i := find(got)
		return i >= 0 && got[i] == want, err
	})
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("WPS changed", "id", id)
	return nil
}

// wpsForm lists what the page's button sends, in the same order. The router
// doesn't return a PIN, so the page sends an empty one.
func wpsForm(w WPS) []field {
	mode, choice := w.Mode, "Disabled"
	for code, name := range wpsModes {
		if w.Mode == name {
			mode = fmt.Sprint(code)
		}
	}
	if w.Enabled {
		choice = "PBC"
	}
	return []field{{"_InstID", "-1"}, {"SSID_InstID", instPrefix + w.WiFiID + ".WPS"}, {"Enable", onOff(w.Enabled)},
		{"WPSMode", mode}, {"WpsPINShow", ""}, {"WPSChoose", choice}}
}
