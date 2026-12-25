package f8748q

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	portForwardPage     = "portForwarding"
	portForwardEndpoint = "firewall_portforwarding_lua.lua"
)

// PortForward sends traffic from the internet to a device in the network. Each
// range has the same first and last port if it is a single port.
type PortForward struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	Protocol      string `json:"protocol"` // tcp, udp or tcp+udp
	ExternalFirst int64  `json:"external_port_first"`
	ExternalLast  int64  `json:"external_port_last"`
	Target        string `json:"target"`
	InternalFirst int64  `json:"internal_port_first"`
	InternalLast  int64  `json:"internal_port_last"`
	// Traffic is accepted from this range only. Both are empty for anywhere.
	SourceFirst string `json:"source_first"`
	SourceLast  string `json:"source_last"`
}

// Validate checks a new rule without contacting the router. It ignores the ID.
func (r PortForward) Validate() error {
	return PortForwardUpdate{
		Name: &r.Name, Protocol: &r.Protocol, Target: &r.Target,
		External: &PortRange{r.ExternalFirst, r.ExternalLast},
		Internal: &PortRange{r.InternalFirst, r.InternalLast},
		Source:   &AddressRange{r.SourceFirst, r.SourceLast},
	}.Validate()
}

// PortRange is one port if First and Last are the same.
type PortRange struct{ First, Last int64 }

// AddressRange is one address if First and Last are the same, and any address
// if both are empty.
type AddressRange struct{ First, Last string }

// PortForwardUpdate holds the settings to change; nil fields are left alone.
type PortForwardUpdate struct {
	Name     *string
	Enabled  *bool
	Protocol *string
	External *PortRange
	Target   *string
	Internal *PortRange
	Source   *AddressRange
}

// Validate checks the update without contacting the router.
func (u PortForwardUpdate) Validate() error {
	if u == (PortForwardUpdate{}) {
		return errors.New("nothing to change")
	}
	if u.Name != nil {
		// The router's page counts in UTF-16, like all JavaScript.
		length := len(utf16.Encode([]rune(*u.Name)))
		unprintable := func(r rune) bool { return !unicode.IsPrint(r) }
		if length < 1 || length > 64 || !utf8.ValidString(*u.Name) || strings.ContainsFunc(*u.Name, unprintable) {
			return errors.New("name must be 1 to 64 printable characters")
		}
	}
	if u.Protocol != nil && !slices.Contains([]string{"tcp", "udp", "tcp+udp"}, *u.Protocol) {
		return errors.New("protocol must be tcp, udp or tcp+udp")
	}
	if u.External != nil && !u.External.valid() {
		return errors.New("external ports must be from 1 to 65535, the lowest first")
	}
	if u.Internal != nil && !u.Internal.valid() {
		return errors.New("internal ports must be from 1 to 65535, the lowest first")
	}
	if u.Target != nil {
		if _, ok := parseIPv4(*u.Target); !ok {
			return errors.New("target must be an IPv4 address")
		}
	}
	if u.Source != nil && *u.Source != (AddressRange{}) {
		first, ok1 := parseIPv4(u.Source.First)
		last, ok2 := parseIPv4(u.Source.Last)
		if !ok1 || !ok2 || last.Less(first) {
			return errors.New("source must be an IPv4 address or a range of them, the lowest first")
		}
	}
	return nil
}

func (p PortRange) valid() bool { return p.First >= 1 && p.First <= p.Last && p.Last <= 65535 }

func parseIPv4(text string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(text)
	return ip, err == nil && ip.Is4() && !ip.IsUnspecified()
}

// Apply returns the rule with the settings of the update.
func (u PortForwardUpdate) Apply(rule PortForward) PortForward {
	if u.Name != nil {
		rule.Name = *u.Name
	}
	if u.Enabled != nil {
		rule.Enabled = *u.Enabled
	}
	if u.Protocol != nil {
		rule.Protocol = *u.Protocol
	}
	if u.External != nil {
		rule.ExternalFirst, rule.ExternalLast = u.External.First, u.External.Last
	}
	if u.Target != nil {
		rule.Target = *u.Target
	}
	if u.Internal != nil {
		rule.InternalFirst, rule.InternalLast = u.Internal.First, u.Internal.Last
	}
	if u.Source != nil {
		rule.SourceFirst, rule.SourceLast = u.Source.First, u.Source.Last
	}
	return rule
}

var portForwardIDPattern = regexp.MustCompile(`(?i)^PtMapping([1-9][0-9]*)$`)

// ParsePortForwardID returns the canonical form of a rule ID, such as
// PtMapping1 for "ptmapping1".
func ParsePortForwardID(id string) (string, error) {
	match := portForwardIDPattern.FindStringSubmatch(id)
	if match == nil {
		return "", errors.New("invalid port forwarding ID: expected PtMapping1, PtMapping2, ...")
	}
	return "PtMapping" + match[1], nil
}

// ListPortForwards returns every rule, enabled or not.
func (c *Client) ListPortForwards(ctx context.Context) ([]PortForward, error) {
	rules, _, err := c.portForwards(ctx)
	return rules, err
}

// portForwards also returns the fields of each rule as the router sent them.
func (c *Client) portForwards(ctx context.Context) ([]PortForward, []map[string]string, error) {
	if _, err := c.openPage(ctx, portForwardPage); err != nil {
		return nil, nil, err
	}
	data, err := c.read(ctx, portForwardEndpoint)
	if err != nil {
		return nil, nil, err
	}
	rules := []PortForward{}
	for _, r := range data["OBJ_FWPM_ID"] {
		protocol := strings.ToLower(r["Protocol"])
		if protocol == "both" {
			protocol = "tcp+udp"
		}
		rules = append(rules, PortForward{
			ID:            lastPart(r["_InstID"]),
			Name:          r["Alias"],
			Enabled:       r["Enable"] == "1",
			Protocol:      protocol,
			ExternalFirst: c.number(r, "ExternalPort"),
			ExternalLast:  c.number(r, "ExternalPortEndRange"),
			Target:        r["InternalClient"],
			InternalFirst: c.number(r, "InternalPort"),
			InternalLast:  c.number(r, "InternalPortEndRange"),
			SourceFirst:   address(r["RemoteHost"]),
			SourceLast:    address(r["RemoteHostEndRange"]),
		})
	}
	return rules, data["OBJ_FWPM_ID"], nil
}

// findPortForward returns all rules, and the position and fields of one.
func (c *Client) findPortForward(ctx context.Context, id string) ([]PortForward, int, map[string]string, error) {
	id, err := ParsePortForwardID(id)
	if err != nil {
		return nil, 0, nil, err
	}
	rules, fields, err := c.portForwards(ctx)
	if err != nil {
		return nil, 0, nil, err
	}
	i := slices.IndexFunc(rules, func(r PortForward) bool { return r.ID == id })
	if i < 0 {
		return nil, 0, nil, fmt.Errorf("router has no port forwarding rule %s", id)
	}
	return rules, i, fields[i], nil
}

// AddPortForward adds a rule, ignoring its ID, and confirms the result by
// reading it back. The returned rule has the ID that the router gave it. After
// an error, list the rules before trying again: it may have been added.
func (c *Client) AddPortForward(ctx context.Context, rule PortForward) (PortForward, error) {
	if err := rule.Validate(); err != nil {
		return PortForward{}, err
	}
	before, err := c.ListPortForwards(ctx)
	if err != nil {
		return PortForward{}, err
	}
	c.log.Info("adding port forward", "name", rule.Name)
	fields := map[string]string{"_InstID": "-1", "AllInterface": "1"}
	if err := c.submit(ctx, portForwardPage, portForwardEndpoint, "Apply", portForwardForm(fields, rule)); err != nil {
		return PortForward{}, fmt.Errorf("add port forward: %w", err)
	}
	after, err := c.confirmPortForwards(ctx, "new rule", before, append(slices.Clone(before), rule))
	if err != nil {
		return PortForward{}, fmt.Errorf("add port forward: %w", err)
	}
	// Prefer a new ID, in case there already was an identical rule.
	added := findContent(after, rule, func(id string) bool {
		return !slices.ContainsFunc(before, func(r PortForward) bool { return r.ID == id })
	})
	c.log.Info("port forward added", "id", added.ID)
	return added, nil
}

// UpdatePortForward changes one rule and confirms the result by reading it
// back. It returns the changed rule.
func (c *Client) UpdatePortForward(ctx context.Context, id string, update PortForwardUpdate) (PortForward, error) {
	if err := update.Validate(); err != nil {
		return PortForward{}, err
	}
	before, i, fields, err := c.findPortForward(ctx, id)
	if err != nil {
		return PortForward{}, err
	}
	current := before[i]
	rule := update.Apply(current)
	if rule == current {
		c.log.Info("port forward is already as requested", "id", rule.ID)
		return rule, nil
	}
	form := portForwardForm(fields, rule)
	if switched := (PortForwardUpdate{Enabled: &rule.Enabled}).Apply(current); switched == rule {
		form = []field{{"Enable", oneZero(rule.Enabled)}, {"_InstID", fields["_InstID"]}} // what the page's on/off switch sends
	}
	c.log.Info("changing port forward", "id", rule.ID, "name", current.Name)
	if err := c.submit(ctx, portForwardPage, portForwardEndpoint, "Apply", form); err != nil {
		return PortForward{}, fmt.Errorf("%s: %w", rule.ID, err)
	}
	want := slices.Clone(before)
	want[i] = rule
	after, err := c.confirmPortForwards(ctx, rule.ID, before, want)
	if err != nil {
		return PortForward{}, fmt.Errorf("%s: %w", rule.ID, err)
	}
	c.log.Info("port forward changed", "id", rule.ID)
	return findContent(after, rule, func(id string) bool { return id == rule.ID }), nil
}

// RemovePortForward removes one rule, confirms that it is gone, and returns
// what it was.
func (c *Client) RemovePortForward(ctx context.Context, id string) (PortForward, error) {
	before, i, fields, err := c.findPortForward(ctx, id)
	if err != nil {
		return PortForward{}, err
	}
	rule := before[i]
	c.log.Info("removing port forward", "id", rule.ID, "name", rule.Name)
	if err := c.submit(ctx, portForwardPage, portForwardEndpoint, "Delete", portForwardForm(fields, rule)); err != nil {
		return PortForward{}, fmt.Errorf("%s: %w", rule.ID, err)
	}
	if _, err := c.confirmPortForwards(ctx, rule.ID, before, slices.Delete(slices.Clone(before), i, i+1)); err != nil {
		return PortForward{}, fmt.Errorf("%s: %w", rule.ID, err)
	}
	c.log.Info("port forward removed", "id", rule.ID)
	return rule, nil
}

// portForwardForm lists what the page's buttons send, in the same order. It
// starts from the current fields, to keep those that PortForward lacks.
func portForwardForm(current map[string]string, rule PortForward) []field {
	values := maps.Clone(current)
	protocol := strings.ToUpper(rule.Protocol)
	if rule.Protocol == "tcp+udp" {
		protocol = "BOTH"
	}
	anyAddress := func(ip string) string {
		if ip == "" {
			return "0.0.0.0"
		}
		return ip
	}
	maps.Copy(values, map[string]string{
		"Enable":               oneZero(rule.Enabled),
		"RemoteHost":           anyAddress(rule.SourceFirst),
		"RemoteHostEndRange":   anyAddress(rule.SourceLast),
		"Alias":                rule.Name,
		"Protocol":             protocol,
		"InternalClient":       rule.Target,
		"ExternalPort":         strconv.FormatInt(rule.ExternalFirst, 10),
		"ExternalPortEndRange": strconv.FormatInt(rule.ExternalLast, 10),
		"InternalPort":         strconv.FormatInt(rule.InternalFirst, 10),
		"InternalPortEndRange": strconv.FormatInt(rule.InternalLast, 10),
	})
	var form []field
	for _, name := range []string{
		"Enable", "_InstID", "RemoteHost", "RemoteHostEndRange", "AllInterface", "Interface", "Alias", "Description",
		"Protocol", "InternalClient", "ExternalPort", "ExternalPortEndRange", "InternalPort", "InternalPortEndRange",
	} {
		if name == "Interface" && values["AllInterface"] == "1" {
			continue
		}
		form = append(form, field{name, values[name]})
	}
	return form
}

func oneZero(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

// confirmPortForwards waits until the router has exactly the wanted rules. It
// ignores IDs, because the router might number the rules again.
func (c *Client) confirmPortForwards(ctx context.Context, id string, before, want []PortForward) ([]PortForward, error) {
	var got []PortForward
	err := c.confirm(ctx, id, func() (done bool, err error) {
		got, err = c.ListPortForwards(ctx)
		return maps.Equal(countContents(got), countContents(want)), err
	})
	if errors.Is(err, errNotApplied) && !maps.Equal(countContents(got), countContents(before)) {
		return nil, errors.New("the rules are not as expected after the change: list them to see what happened")
	}
	return got, err
}

func countContents(rules []PortForward) map[PortForward]int {
	counts := map[PortForward]int{}
	for _, rule := range rules {
		rule.ID = ""
		counts[rule]++
	}
	return counts
}

// findContent returns the rule with the same settings, whatever its ID. If
// there are several, it prefers one whose ID is preferred.
func findContent(rules []PortForward, like PortForward, preferred func(id string) bool) PortForward {
	var found PortForward
	for _, rule := range rules {
		like.ID = rule.ID
		if rule == like && (found.ID == "" || preferred(rule.ID)) {
			found = rule
		}
	}
	return found
}
