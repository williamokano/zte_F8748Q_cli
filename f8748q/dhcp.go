package f8748q

import "context"

// readLeases returns the DHCP server's address table. The router keeps a
// device there until its lease ends, also after it disconnects.
func (c *Client) readLeases(ctx context.Context) ([]map[string]string, error) {
	if _, err := c.openPage(ctx, "lanMgrIpv4"); err != nil {
		return nil, err
	}
	data, err := c.read(ctx, "Localnet_LanMgrIpv4_DHCPHostInfo_lua.lua")
	if err != nil {
		return nil, err
	}
	var leases []map[string]string
	for _, lease := range data["OBJ_DHCPHOSTINFO_ID"] {
		// The router's page hides entries without an address: they have expired.
		if lease["IPAddr"] != "" {
			leases = append(leases, lease)
		}
	}
	return leases, nil
}
