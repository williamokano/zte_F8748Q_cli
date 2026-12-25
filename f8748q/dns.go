package f8748q

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

const (
	dnsPage         = "dns"
	dnsHostEndpoint = "dns_hostname_lua.lua"
	// dnsHostManual is what the page sends as LeaseTime for names added by hand.
	dnsHostManual = "isDNSHOSTInst"
)

// DNSHost is a name that the router answers for in the local network.
type DNSHost struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	// FromDHCP means that the router added the name by itself, so it can't be
	// removed. This comes from the router's page and was never seen.
	FromDHCP bool `json:"from_dhcp"`
}

func (h DNSHost) itemID() string { return h.ID }

func (h DNSHost) content() DNSHost {
	h.ID, h.Name = "", strings.ToLower(h.Name)
	return h
}

var hostNamePattern = regexp.MustCompile(`^(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?))*$`)

// Validate checks a new name without contacting the router. It ignores the ID.
func (h DNSHost) Validate() error {
	if _, err := netip.ParseAddr(h.Name); err == nil || len(h.Name) > 253 || !hostNamePattern.MatchString(h.Name) {
		return errors.New("name must be a host name, such as nas or nas.home: letters, digits and hyphens, with dots in between")
	}
	if _, ok := parseIPv4(h.IP); !ok {
		return errors.New("IP must be an IPv4 address")
	}
	return nil
}

// ParseDNSHostID returns the canonical form of an ID, such as DNSHL1 for "dnshl1".
func ParseDNSHostID(id string) (string, error) {
	return parseItemID(id, "DNSHL", "DNS name")
}

// ListDNSHosts returns the configured names.
func (c *Client) ListDNSHosts(ctx context.Context) ([]DNSHost, error) {
	hosts, _, err := c.dnsHosts(ctx)
	return hosts, err
}

// dnsHosts also returns the full ID of each name.
func (c *Client) dnsHosts(ctx context.Context) ([]DNSHost, []string, error) {
	data, err := c.readPage(ctx, dnsPage, dnsHostEndpoint)
	if err != nil {
		return nil, nil, err
	}
	hosts, ids := []DNSHost{}, []string{}
	for _, h := range data["ALLDNSHOST"] {
		// Names added by hand come without LeaseTime. The page then keeps its default.
		lease, hasLease := h["LeaseTime"]
		hosts = append(hosts, DNSHost{ID: lastPart(h["_InstID"]), Name: h["HostName"], IP: h["IPAddress"],
			FromDHCP: hasLease && lease != dnsHostManual})
		ids = append(ids, h["_InstID"])
	}
	return hosts, ids, nil
}

// listManualDNSHosts leaves out names from DHCP, which can change at any time.
func (c *Client) listManualDNSHosts(ctx context.Context) ([]DNSHost, error) {
	hosts, err := c.ListDNSHosts(ctx)
	return manualDNSHosts(hosts), err
}

func manualDNSHosts(hosts []DNSHost) []DNSHost {
	return slices.DeleteFunc(slices.Clone(hosts), func(h DNSHost) bool { return h.FromDHCP })
}

// AddDNSHost adds a name, ignoring its ID, and confirms the result by reading it
// back. The returned name has the ID that the router gave it. After an error,
// list the names before trying again: it may have been added.
func (c *Client) AddDNSHost(ctx context.Context, host DNSHost) (DNSHost, error) {
	host.FromDHCP = false
	if err := host.Validate(); err != nil {
		return DNSHost{}, err
	}
	all, err := c.ListDNSHosts(ctx)
	if err != nil {
		return DNSHost{}, err
	}
	for _, other := range all {
		if strings.EqualFold(other.Name, host.Name) {
			return DNSHost{}, fmt.Errorf("%s already exists: %s", host.Name, other.ID)
		}
	}
	before := manualDNSHosts(all)
	c.log.Info("adding DNS name", "name", host.Name)
	if err := c.submit(ctx, dnsPage, dnsHostEndpoint, "Apply", dnsHostForm("-1", host)); err != nil {
		return DNSHost{}, fmt.Errorf("add DNS name: %w", err)
	}
	after, err := confirmList(ctx, c, "new DNS name", c.listManualDNSHosts, before, append(slices.Clone(before), host))
	if err != nil {
		return DNSHost{}, fmt.Errorf("add DNS name: %w", err)
	}
	added := findAdded(before, after, host)
	c.log.Info("DNS name added", "id", added.ID)
	return added, nil
}

// RemoveDNSHost removes one name, confirms that it is gone, and returns what it
// was.
func (c *Client) RemoveDNSHost(ctx context.Context, id string) (DNSHost, error) {
	id, err := ParseDNSHostID(id)
	if err != nil {
		return DNSHost{}, err
	}
	all, ids, err := c.dnsHosts(ctx)
	if err != nil {
		return DNSHost{}, err
	}
	i := slices.IndexFunc(all, func(h DNSHost) bool { return h.ID == id })
	if i < 0 {
		return DNSHost{}, fmt.Errorf("router has no DNS name %s", id)
	}
	host := all[i]
	if host.FromDHCP {
		return DNSHost{}, fmt.Errorf("%s (%s) comes from DHCP, so it can't be removed", id, host.Name)
	}
	c.log.Info("removing DNS name", "id", id, "name", host.Name)
	if err := c.submit(ctx, dnsPage, dnsHostEndpoint, "Delete", dnsHostForm(ids[i], host)); err != nil {
		return DNSHost{}, fmt.Errorf("%s: %w", id, err)
	}
	want := manualDNSHosts(slices.Delete(slices.Clone(all), i, i+1))
	if _, err := confirmList(ctx, c, id, c.listManualDNSHosts, manualDNSHosts(all), want); err != nil {
		return DNSHost{}, fmt.Errorf("%s: %w", id, err)
	}
	c.log.Info("DNS name removed", "id", id)
	return host, nil
}

// dnsHostForm lists what the page's buttons send, in the same order.
func dnsHostForm(id string, h DNSHost) []field {
	return []field{{"_InstID", id}, {"OBJID", "DNS"}, {"LeaseTime", dnsHostManual}, {"HostName", h.Name}, {"IPAddress", h.IP}}
}
