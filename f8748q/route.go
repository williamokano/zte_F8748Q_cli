package f8748q

import (
	"context"
	"net"
	"strconv"
)

// Route says where the router sends traffic for a destination.
type Route struct {
	Destination string `json:"destination"` // such as 192.0.2.0/24
	Gateway     string `json:"gateway"`     // empty if directly connected
	Interface   string `json:"interface"`
}

// ListRoutes returns the routing table in use, IPv4 first.
func (c *Client) ListRoutes(ctx context.Context) ([]Route, error) {
	if _, err := c.openPage(ctx, "routeIpv4"); err != nil {
		return nil, err
	}
	v4, err := c.read(ctx, "route_routetableipv4_lua.lua")
	if err != nil {
		return nil, err
	}
	if _, err := c.openPage(ctx, "routeIpv6"); err != nil {
		return nil, err
	}
	v6, err := c.read(ctx, "route_routetableipv6_lua.lua")
	if err != nil {
		return nil, err
	}
	routes := []Route{}
	for _, r := range v4["OBJ_ROUTETABLE_ID"] {
		mask := r["DestIPMask"]
		if ip := net.ParseIP(mask).To4(); ip != nil {
			if ones, bits := net.IPMask(ip).Size(); bits != 0 {
				mask = strconv.Itoa(ones)
			}
		}
		routes = append(routes, Route{Destination: r["DestIP"] + "/" + mask, Gateway: address(r["GWIP"]), Interface: r["Interface"]})
	}
	for _, r := range v6["OBJ_ROUTETABLE6_ID"] {
		routes = append(routes, Route{Destination: r["DestIP"] + "/" + r["PrefixLen"], Gateway: address(r["GWIP"]), Interface: r["Interface"]})
	}
	return routes, nil
}
