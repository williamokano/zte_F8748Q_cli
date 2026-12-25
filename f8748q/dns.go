package f8748q

import "context"

// DNSHost is a name that the router answers for in the local network.
type DNSHost struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
}

// ListDNSHosts returns the configured names. The field names come from the
// router's page: this was never tried with a name configured.
func (c *Client) ListDNSHosts(ctx context.Context) ([]DNSHost, error) {
	data, err := c.readPage(ctx, "dns", "dns_hostname_lua.lua")
	if err != nil {
		return nil, err
	}
	hosts := []DNSHost{}
	for _, h := range data["OBJ_DNSHOST_ID"] {
		hosts = append(hosts, DNSHost{ID: lastPart(h["_InstID"]), Name: h["HostName"], IP: h["IPAddress"]})
	}
	return hosts, nil
}
