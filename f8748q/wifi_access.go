package f8748q

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	accessPage         = "wlanAdvanced"
	accessModeEndpoint = "wlan_macfilteraclpolicy_lua.lua"
	accessRuleEndpoint = "wlan_macfilterrule_lua.lua"
)

// accessModes maps the modes of WiFiAccess to the router's.
var accessModes = []struct{ name, value string }{{"off", "Disabled"}, {"block", "Ban"}, {"allow", "Allow"}}

func accessModeName(value string) string {
	for _, m := range accessModes {
		if m.value == value {
			return m.name
		}
	}
	return value
}

func accessModeValue(name string) (string, error) {
	for _, m := range accessModes {
		if m.name == name {
			return m.value, nil
		}
	}
	return "", errors.New("mode must be off, block or allow")
}

// ValidateAccessMode checks a mode without contacting the router.
func ValidateAccessMode(mode string) error {
	_, err := accessModeValue(mode)
	return err
}

// Validate checks a new rule without contacting the router. It ignores the ID.
func (r WiFiAccessRule) Validate() error {
	return ReservationUpdate{Name: &r.Name, MAC: &r.MAC}.Validate() // the same limits
}

// accessItem is a rule together with its network.
type accessItem struct {
	WiFiAccessRule
	wifiID string
	path   string // the router's full ID
}

func (i accessItem) itemID() string { return i.path }

func (i accessItem) content() accessItem {
	i.ID, i.path, i.MAC = "", "", canonicalMAC(i.MAC)
	return i
}

func (c *Client) accessItems(ctx context.Context) ([]accessItem, error) {
	data, err := c.readPage(ctx, accessPage, accessRuleEndpoint)
	if err != nil {
		return nil, err
	}
	var items []accessItem
	for _, r := range data["OBJ_ACLCFG_ID"] {
		items = append(items, accessItem{
			WiFiAccessRule: WiFiAccessRule{ID: lastPart(r["_InstID"]), Name: r["Name"], MAC: r["MACAddress"]},
			wifiID:         strings.TrimPrefix(r["Interface"], instPrefix),
			path:           r["_InstID"],
		})
	}
	return items, nil
}

// accessModesNow returns the router's mode of every network, in its order.
func (c *Client) accessModesNow(ctx context.Context) ([][2]string, error) {
	data, err := c.readPage(ctx, accessPage, accessModeEndpoint)
	if err != nil {
		return nil, err
	}
	var modes [][2]string
	for _, p := range data["OBJ_WLANAP_ID"] {
		modes = append(modes, [2]string{strings.TrimPrefix(p["_InstID"], instPrefix), p["ACLPolicy"]})
	}
	return modes, nil
}

// SetWiFiAccessMode decides what the rules of a network do: off ignores them,
// block refuses the listed devices, and allow refuses all others. It never allows
// only an empty list. Unless force is set, it also refuses allow if that would cut
// off a device that is connected now.
func (c *Client) SetWiFiAccessMode(ctx context.Context, id, mode string, force bool) error {
	id, err := ParseWiFiID(id)
	if err != nil {
		return err
	}
	value, err := accessModeValue(mode)
	if err != nil {
		return err
	}
	modes, err := c.accessModesNow(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(modes, func(m [2]string) bool { return m[0] == id })
	if i < 0 {
		return fmt.Errorf("router has no WiFi %s", id)
	}
	if modes[i][1] == value {
		c.log.Info("WiFi access is already as requested", "id", id)
		return nil
	}
	if mode == "allow" {
		if err := c.checkAllow(ctx, id, force); err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
	}
	want := slices.Clone(modes)
	want[i][1] = value

	// One form sets the mode of all networks. The last field comes from the
	// page's hidden template.
	form := []field{{"_InstNum", strconv.Itoa(len(want))}}
	for i, m := range want {
		if m[1] == "" {
			return fmt.Errorf("router did not return the mode of %s, which must be sent back", m[0])
		}
		form = append(form, field{fmt.Sprintf("_InstID_%d", i), instPrefix + m[0]}, field{fmt.Sprintf("ACLPolicy_%d", i), m[1]})
	}
	form = append(form, field{"_InstID", ""})
	c.log.Info("changing WiFi access", "id", id, "mode", mode)
	if err := c.apply(ctx, accessPage, accessModeEndpoint, form); err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	err = c.confirm(ctx, id, func() (bool, error) {
		got, err := c.accessModesNow(ctx)
		return slices.Equal(got, want), err
	})
	if err != nil {
		return fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("WiFi access changed", "id", id)
	return nil
}

// checkAllow prevents cutting off devices by mistake.
func (c *Client) checkAllow(ctx context.Context, id string, force bool) error {
	items, err := c.accessItems(ctx)
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	for _, item := range items {
		if item.wifiID == id {
			listed[canonicalMAC(item.MAC)] = true
		}
	}
	if len(listed) == 0 {
		return errors.New("there are no rules, so no device could connect: add one first")
	}
	if force {
		return nil
	}
	clients, err := c.ListWiFiClients(ctx)
	if err != nil {
		return err
	}
	var missing []string
	for _, client := range clients {
		if client.WiFiID == id && !listed[canonicalMAC(client.MAC)] {
			missing = append(missing, client.MAC)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("this would cut off devices that are connected now: %s", strings.Join(missing, ", "))
	}
	return nil
}

// AddWiFiAccessRule adds a device to the list of a network, ignoring the ID of
// the rule, and confirms the result by reading it back. What the rule does
// depends on the mode. After an error, list the rules before trying again: it may
// have been added.
func (c *Client) AddWiFiAccessRule(ctx context.Context, wifiID string, rule WiFiAccessRule) (WiFiAccessRule, error) {
	fail := func(err error) (WiFiAccessRule, error) { return WiFiAccessRule{}, err }
	wifiID, err := ParseWiFiID(wifiID)
	if err != nil {
		return fail(err)
	}
	if err := rule.Validate(); err != nil {
		return fail(err)
	}
	modes, err := c.accessModesNow(ctx)
	if err != nil {
		return fail(err)
	}
	if !slices.ContainsFunc(modes, func(m [2]string) bool { return m[0] == wifiID }) {
		return fail(fmt.Errorf("router has no WiFi %s", wifiID))
	}
	before, err := c.accessItems(ctx)
	if err != nil {
		return fail(err)
	}
	rule.MAC = canonicalMAC(rule.MAC)
	for _, other := range before {
		if other.wifiID == wifiID && canonicalMAC(other.MAC) == rule.MAC {
			return fail(fmt.Errorf("%s already has a rule for %s: %s", wifiID, rule.MAC, other.ID))
		}
	}
	item := accessItem{WiFiAccessRule: rule, wifiID: wifiID}
	c.log.Info("adding WiFi access rule", "wifi", wifiID, "name", rule.Name)
	if err := c.submit(ctx, accessPage, accessRuleEndpoint, "Apply", accessForm("-1", item)); err != nil {
		return fail(fmt.Errorf("add rule: %w", err))
	}
	after, err := confirmList(ctx, c, "new WiFi access rule", c.accessItems, before, append(slices.Clone(before), item))
	if err != nil {
		return fail(fmt.Errorf("add rule: %w", err))
	}
	added := findAdded(before, after, item).WiFiAccessRule
	c.log.Info("WiFi access rule added", "id", added.ID)
	return added, nil
}

// RemoveWiFiAccessRule removes one rule, confirms that it is gone, and returns
// what it was. It refuses to remove the last one of a network that only allows
// listed devices.
func (c *Client) RemoveWiFiAccessRule(ctx context.Context, id string) (WiFiAccessRule, error) {
	fail := func(err error) (WiFiAccessRule, error) { return WiFiAccessRule{}, err }
	before, err := c.accessItems(ctx)
	if err != nil {
		return fail(err)
	}
	i := slices.IndexFunc(before, func(item accessItem) bool { return strings.EqualFold(item.ID, id) })
	if i < 0 {
		return fail(errors.New("router has no WiFi access rule with this ID: list them to see the IDs"))
	}
	item, want := before[i], slices.Delete(slices.Clone(before), i, i+1)
	if !slices.ContainsFunc(want, func(other accessItem) bool { return other.wifiID == item.wifiID }) {
		modes, err := c.accessModesNow(ctx)
		if err != nil {
			return fail(err)
		}
		if slices.Contains(modes, [2]string{item.wifiID, "Allow"}) {
			return fail(fmt.Errorf("%s is the last device allowed on %s, so no device could connect: change the mode first", item.ID, item.wifiID))
		}
	}
	c.log.Info("removing WiFi access rule", "id", item.ID, "wifi", item.wifiID, "name", item.Name)
	if err := c.submit(ctx, accessPage, accessRuleEndpoint, "Delete", accessForm(item.path, item)); err != nil {
		return fail(fmt.Errorf("%s: %w", item.ID, err))
	}
	if _, err := confirmList(ctx, c, item.ID, c.accessItems, before, want); err != nil {
		return fail(fmt.Errorf("%s: %w", item.ID, err))
	}
	c.log.Info("WiFi access rule removed", "id", item.ID)
	return item.WiFiAccessRule, nil
}

// accessForm lists what the page's buttons send, in the same order.
func accessForm(id string, item accessItem) []field {
	return []field{{"_InstID", id}, {"MACAddress", item.MAC}, {"Name", item.Name}, {"Interface", instPrefix + item.wifiID}}
}
