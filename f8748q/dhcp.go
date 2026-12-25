package f8748q

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	dhcpEndpoint = "Localnet_LanMgrIpv4_DHCPBasicCfg_lua.lua"
	dhcpObject   = "OBJ_Br0AndDhcpsHosCfg_ID"
)

// Lease is an address the router gave to a device. The router keeps it until
// the lease ends, also after the device disconnects.
type Lease struct {
	Name       string `json:"name"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	PrivateMAC bool   `json:"private_mac"` // see WiFiClient
	Port       string `json:"port"`        // LAN5, or a WiFi ID such as AP3
	// Left is the time until the lease ends: -1 if never, nil if unknown.
	Left *int64 `json:"lease_seconds"`
}

// ListLeases returns the DHCP server's address table.
func (c *Client) ListLeases(ctx context.Context) ([]Lease, error) {
	if _, err := c.openPage(ctx, dhcpPage); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua")
	if err != nil {
		return nil, err
	}
	leases := []Lease{}
	for _, l := range data["OBJ_DHCPHOSTINFO_ID"] {
		// The router's page hides entries without an address: they have expired.
		if l["IPAddr"] == "" {
			continue
		}
		lease := Lease{
			Name:       l["HostName"],
			IP:         l["IPAddr"],
			MAC:        l["MACAddr"],
			PrivateMAC: privateMAC(l["MACAddr"]),
			Port:       portID(l["PhyPortName"]),
		}
		if l["ExpiredTime"] != "" {
			left := c.number(l, "ExpiredTime")
			lease.Left = &left
		}
		leases = append(leases, lease)
	}
	return leases, nil
}

// DHCP holds the settings of the router's DHCP server.
type DHCP struct {
	Enabled  bool     `json:"enabled"`
	RouterIP string   `json:"router_ip"`
	Netmask  string   `json:"netmask"`
	First    string   `json:"first_ip"`
	Last     string   `json:"last_ip"`
	Lease    int64    `json:"lease_seconds"`
	DNS      []string `json:"dns"`
	Domain   string   `json:"domain"`
}

// DHCP reads the settings of the DHCP server.
func (c *Client) DHCP(ctx context.Context) (DHCP, error) {
	server, err := c.setting(ctx, dhcpPage, dhcpEndpoint, dhcpObject)
	if err != nil {
		return DHCP{}, err
	}
	return c.dhcp(server), nil
}

func (c *Client) dhcp(server map[string]string) DHCP {
	return DHCP{
		Enabled:  server["ServerEnable"] == "1",
		RouterIP: server["IPAddr"],
		Netmask:  server["SubnetMask"],
		First:    server["MinAddress"],
		Last:     server["MaxAddress"],
		Lease:    c.number(server, "LeaseTime"),
		DNS:      addresses(server["DNSServer1"], server["DNSServer2"]),
		Domain:   server["DomainName"],
	}
}

// DHCPUpdate holds the settings to change; nil fields are left alone.
type DHCPUpdate struct {
	Range  *AddressRange
	Lease  *int64   // seconds, or -1 for leases that never end
	DNS    []string // one or two servers, which replace the current ones
	Domain *string
}

var domainPattern = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)

// Validate checks the update without contacting the router.
func (u DHCPUpdate) Validate() error {
	if u.Range == nil && u.Lease == nil && u.DNS == nil && u.Domain == nil {
		return errors.New("nothing to change")
	}
	if u.Range != nil {
		first, ok1 := parseIPv4(u.Range.First)
		last, ok2 := parseIPv4(u.Range.Last)
		if !ok1 || !ok2 || last.Less(first) {
			return errors.New("range must be two IPv4 addresses, the lowest first")
		}
	}
	if u.Lease != nil && *u.Lease != -1 && (*u.Lease < 60 || *u.Lease > 157680000) {
		return errors.New("lease time must be from 1 minute to 5 years, or never end")
	}
	if u.DNS != nil {
		if len(u.DNS) < 1 || len(u.DNS) > 2 {
			return errors.New("DNS must be one or two servers")
		}
		for _, server := range u.DNS {
			if _, ok := parseIPv4(server); !ok {
				return errors.New("DNS servers must be IPv4 addresses")
			}
		}
	}
	if u.Domain != nil && !domainPattern.MatchString(*u.Domain) {
		return errors.New("domain must be 1 to 64 letters, digits, hyphens and dots")
	}
	return nil
}

// apply returns the fields with the settings of the update.
func (u DHCPUpdate) apply(fields map[string]string) map[string]string {
	fields = maps.Clone(fields)
	if u.Range != nil {
		fields["MinAddress"], fields["MaxAddress"] = u.Range.First, u.Range.Last
	}
	if u.Lease != nil {
		fields["LeaseTime"] = strconv.FormatInt(*u.Lease, 10)
	}
	if u.DNS != nil {
		fields["DnsServerSource"] = "0" // instead of the servers of the ISP
		fields["DNSServer1"], fields["DNSServer2"] = u.DNS[0], "0.0.0.0"
		if len(u.DNS) == 2 {
			fields["DNSServer2"] = u.DNS[1]
		}
	}
	if u.Domain != nil {
		fields["DomainName"] = *u.Domain
	}
	return fields
}

// check returns an error if the new range can't work.
func (r AddressRange) check(settings DHCP, reservations []Reservation) error {
	lan, err := settings.lan()
	if err != nil {
		return err
	}
	for _, ip := range []string{r.First, r.Last} {
		if err := lan.check(ip); err != nil {
			return err
		}
	}
	if r.contains(settings.RouterIP) {
		return fmt.Errorf("the range includes the router's own address, %s", settings.RouterIP)
	}
	for _, reservation := range reservations {
		if !r.contains(reservation.IP) {
			return fmt.Errorf("the range leaves out %s, which is reserved by %s (%s)", reservation.IP, reservation.ID, reservation.Name)
		}
	}
	return nil
}

func (r AddressRange) contains(ip string) bool {
	first, ok1 := parseIPv4(r.First)
	last, ok2 := parseIPv4(r.Last)
	addr, ok3 := parseIPv4(ip)
	return ok1 && ok2 && ok3 && !addr.Less(first) && !last.Less(addr)
}

// UpdateDHCP changes settings of the DHCP server and confirms the result by
// reading it back. It returns the new settings. The router's page sends all
// settings together, so this also sends back the current value of the others,
// such as the router's own address.
func (c *Client) UpdateDHCP(ctx context.Context, update DHCPUpdate) (DHCP, error) {
	if err := update.Validate(); err != nil {
		return DHCP{}, err
	}
	reservations, err := c.ListReservations(ctx)
	if err != nil {
		return DHCP{}, err
	}
	before, encrypted, err := c.readEncrypted(ctx, dhcpPage, dhcpEndpoint)
	if err != nil {
		return DHCP{}, err
	}
	current, err := one(before, dhcpObject)
	if err != nil {
		return DHCP{}, err
	}
	if err := checkDHCPFields(current); err != nil {
		return DHCP{}, err
	}
	if update.Range != nil {
		if err := update.Range.check(c.dhcp(current), reservations); err != nil {
			return DHCP{}, err
		}
	}
	fields := update.apply(current)
	if maps.Equal(fields, current) {
		c.log.Info("DHCP settings are already as requested")
		return c.dhcp(current), nil
	}
	form, err := c.dhcpForm(fields, encrypted[dhcpObject])
	if err != nil {
		return DHCP{}, err
	}
	c.log.Info("changing DHCP settings")
	if err := c.apply(ctx, dhcpPage, dhcpEndpoint, form); err != nil {
		// The page treats this error as success, and loads the reservations again.
		if refused := (routerError{}); errors.As(err, &refused) && refused.id == "-1381" {
			return DHCP{}, fmt.Errorf("the settings and reservations may have changed, check both: %w", err)
		}
		return DHCP{}, err
	}
	want := maps.Clone(before)
	want[dhcpObject] = slices.Clone(before[dhcpObject])
	want[dhcpObject][0] = fields
	var got objects
	err = c.confirm(ctx, "DHCP", func() (done bool, err error) {
		got, err = c.readPage(ctx, dhcpPage, dhcpEndpoint)
		return reflect.DeepEqual(got, want), err
	})
	if errors.Is(err, errNotApplied) && !reflect.DeepEqual(got, before) {
		err = errors.New("the settings are not as expected after the change: check them to see what happened")
	}
	// Check these even after an error, because they matter more.
	after, listErr := c.ListReservations(ctx)
	if listErr != nil {
		listErr = fmt.Errorf("could not check the reservations after the change: %w", listErr)
	} else if !slices.Equal(after, reservations) {
		listErr = errors.New("the change also changed the reservations: list them to see what is left")
	}
	if err := errors.Join(err, listErr); err != nil {
		return DHCP{}, err
	}
	c.log.Info("DHCP settings changed")
	return c.dhcp(fields), nil
}

// checkDHCPFields refuses to continue if a current value is missing or wasn't
// decrypted: sending it back could cut every device off.
func checkDHCPFields(fields map[string]string) error {
	valid := func(name string, ok bool) error {
		if ok {
			return nil
		}
		return fmt.Errorf("router did not return a usable %s, which must be sent back", name)
	}
	isIP := func(name string) error {
		_, ok := parseIPv4(fields[name])
		return valid(name, ok)
	}
	_, err := strconv.ParseInt(fields["LeaseTime"], 10, 64)
	_, hasDomain := fields["DomainName"]
	source := fields["DnsServerSource"]
	errs := []error{
		valid("_InstID", fields["_InstID"] != ""),
		isIP("IPAddr"), isIP("SubnetMask"), isIP("MinAddress"), isIP("MaxAddress"),
		valid("LeaseTime", err == nil),
		valid("ServerEnable", fields["ServerEnable"] == "0" || fields["ServerEnable"] == "1"),
		valid("DnsServerSource", source == "0" || source == "1"),
		valid("DomainName", hasDomain),
	}
	if source == "0" {
		for _, name := range []string{"DNSServer1", "DNSServer2"} {
			_, ok := parseIPv4(fields[name])
			errs = append(errs, valid(name, ok || fields[name] == "0.0.0.0"))
		}
	}
	return errors.Join(errs...)
}

// dhcpForm lists what the page's Apply button sends, in the same order.
func (c *Client) dhcpForm(values map[string]string, encrypted []string) ([]field, error) {
	router, err := url.Parse(c.base)
	if err != nil {
		return nil, err
	}
	key, err := newFormKey()
	if err != nil {
		return nil, err
	}
	form := []field{{"IF_URL_HOST", router.Hostname()}}
	for _, name := range []string{
		"_InstID", "IPAddr", "SubMask", "SubnetMask", "MinAddress", "MaxAddress", "IPRouters", "DNSServer1", "DNSServer2",
		"LeaseTime", "ServerEnable", "DnsServerSource", "DomainName",
	} {
		value := values[name]
		switch {
		case name == "SubMask":
			value = values["SubnetMask"]
		case strings.HasPrefix(name, "DNSServer") && values["DnsServerSource"] == "1":
			continue
		}
		// The page also encrypts fields whose names only start like one in the list.
		if value != "" && slices.ContainsFunc(encrypted, func(prefix string) bool { return strings.HasPrefix(name, prefix) }) {
			if value, err = key.encrypt(value); err != nil {
				return nil, err
			}
		}
		form = append(form, field{name, value})
	}
	if len(encrypted) == 0 {
		return form, nil
	}
	encode, err := key.field(c.key)
	return append(form, encode), err
}
